package record_control

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"reflect"
	"sort"
	"strconv"
	"strings"

	recordcontrolv1 "github.com/vahidei/rcd-contracts/gen/go/api/record_control/v1"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

var _ recordcontrolv1.RecordControlServiceServer = (*Module)(nil)

func (m *Module) Create(ctx context.Context, req *recordcontrolv1.RecordRequest) (*recordcontrolv1.RecordResponse, error) {
	if req == nil {
		return nil, invalidArgument("request is required")
	}

	s, err := m.lookupTable(req.GetTable())
	if err != nil {
		return nil, err
	}

	record, err := protoRecordToMap(req.GetRecord())
	if err != nil {
		return nil, invalidArgument(err.Error())
	}

	instance := reflect.New(s.ModelType)
	if err := setModelFields(ctx, instance, s, record, false); err != nil {
		return nil, invalidArgument(err.Error())
	}

	if err := m.db.WithContext(ctx).Create(instance.Interface()).Error; err != nil {
		slog.ErrorContext(ctx, "record create failed", "table", s.Table, "error", err)
		return nil, databaseError("create", s.Table, err)
	}

	slog.InfoContext(ctx, "record created", "table", s.Table)

	response, err := modelToRecord(instance.Elem(), s)
	if err != nil {
		return nil, internalError(err.Error())
	}
	return &recordcontrolv1.RecordResponse{Record: response}, nil
}

func (m *Module) Update(ctx context.Context, req *recordcontrolv1.RecordRequest) (*recordcontrolv1.RecordResponse, error) {
	if req == nil {
		return nil, invalidArgument("request is required")
	}

	s, err := m.lookupTable(req.GetTable())
	if err != nil {
		return nil, err
	}

	record, err := protoRecordToMap(req.GetRecord())
	if err != nil {
		return nil, invalidArgument(err.Error())
	}

	keys, err := primaryKeyValues(s, record)
	if err != nil {
		return nil, invalidArgument(err.Error())
	}

	slog.DebugContext(ctx, "record update requested", "table", s.Table, "fields", len(record))

	changes := make(map[string]any, len(record))
	for column, value := range record {
		if _, isKey := keys[column]; isKey {
			continue
		}
		field := s.FieldsByDBName[column]
		if field == nil {
			return nil, invalidArgument(fmt.Sprintf("unknown field %q", column))
		}
		if !field.Updatable {
			continue
		}
		converted, err := coerceForField(value, field)
		if err != nil {
			return nil, invalidArgument(fmt.Sprintf("field %q: %v", column, err))
		}
		changes[column] = converted
	}

	instance := reflect.New(s.ModelType)
	if err := setModelFields(ctx, instance, s, keys, true); err != nil {
		return nil, invalidArgument(err.Error())
	}

	tx := m.db.WithContext(ctx).Model(instance.Interface())
	for column, value := range keys {
		tx = tx.Where(fmt.Sprintf("%s = ?", tx.Statement.Quote(column)), value)
	}

	if len(changes) > 0 {
		if err := tx.Updates(changes).Error; err != nil {
			slog.ErrorContext(ctx, "record update failed", "table", s.Table, "error", err)
			return nil, databaseError("update", s.Table, err)
		}
	}

	found := reflect.New(s.ModelType)
	query := m.db.WithContext(ctx).Model(found.Interface())
	query, err = applyPrimaryKeyWhere(query, s, keys)
	if err != nil {
		return nil, invalidArgument(err.Error())
	}
	if err := query.First(found.Interface()).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			slog.WarnContext(ctx, "record not found for update", "table", s.Table)
			return nil, notFound(fmt.Sprintf("record not found in table %q", s.Table))
		}
		slog.ErrorContext(ctx, "failed to load updated record", "table", s.Table, "error", err)
		return nil, databaseError("load updated record", s.Table, err)
	}

	slog.InfoContext(ctx, "record updated", "table", s.Table, "fields", len(changes))

	response, err := modelToRecord(found.Elem(), s)
	if err != nil {
		return nil, internalError(err.Error())
	}
	return &recordcontrolv1.RecordResponse{Record: response}, nil
}

func (m *Module) Delete(ctx context.Context, req *recordcontrolv1.RecordRequest) (*recordcontrolv1.DeleteResponse, error) {
	if req == nil {
		return nil, invalidArgument("request is required")
	}

	s, err := m.lookupTable(req.GetTable())
	if err != nil {
		return nil, err
	}

	record, err := protoRecordToMap(req.GetRecord())
	if err != nil {
		return nil, invalidArgument(err.Error())
	}
	keys, err := primaryKeyValues(s, record)
	if err != nil {
		return nil, invalidArgument(err.Error())
	}

	instance := reflect.New(s.ModelType)
	tx, err := applyPrimaryKeyWhere(m.db.WithContext(ctx).Model(instance.Interface()), s, keys)
	if err != nil {
		return nil, invalidArgument(err.Error())
	}

	result := tx.Delete(instance.Interface())
	if result.Error != nil {
		slog.ErrorContext(ctx, "record delete failed", "table", s.Table, "error", result.Error)
		return nil, databaseError("delete", s.Table, result.Error)
	}

	deleted := result.RowsAffected > 0
	slog.InfoContext(ctx, "record delete completed", "table", s.Table, "deleted", deleted)
	return &recordcontrolv1.DeleteResponse{Deleted: deleted}, nil
}

func (m *Module) List(ctx context.Context, req *recordcontrolv1.ListRequest) (*recordcontrolv1.ListResponse, error) {
	if req == nil {
		return nil, invalidArgument("request is required")
	}

	s, err := m.lookupTable(req.GetTable())
	if err != nil {
		return nil, err
	}

	limit := req.GetLimit()
	if limit == 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	tx := m.db.WithContext(ctx).Model(reflect.New(s.ModelType).Interface())

	for _, filter := range req.GetFilters() {
		tx, err = applyFilter(tx, s, filter)
		if err != nil {
			return nil, invalidArgument(err.Error())
		}
	}

	for _, sort := range req.GetSorts() {
		field := resolveField(s, sort.GetField())
		if field == nil {
			return nil, invalidArgument(fmt.Sprintf("unknown sort field %q", sort.GetField()))
		}
		direction := "ASC"
		if sort.GetDirection() == recordcontrolv1.Direction_DESC {
			direction = "DESC"
		}
		tx = tx.Order(fmt.Sprintf("%s %s", tx.Statement.Quote(field.DBName), direction))
	}

	// Stable default ordering is required for predictable cursor pagination.
	if len(req.GetSorts()) == 0 {
		for _, field := range s.PrimaryFields {
			tx = tx.Order(fmt.Sprintf("%s ASC", tx.Statement.Quote(field.DBName)))
		}
	}

	offset, err := decodeCursor(req.GetCursor())
	if err != nil {
		return nil, invalidArgument(err.Error())
	}
	if req.GetDirection() == recordcontrolv1.CursorDirection_PREVIOUS {
		offset -= int64(limit)
		if offset < 0 {
			offset = 0
		}
	}
	tx = tx.Offset(int(offset)).Limit(int(limit) + 1)

	rows := reflect.New(reflect.SliceOf(s.ModelType))
	if err := tx.Find(rows.Interface()).Error; err != nil {
		slog.ErrorContext(ctx, "record list failed", "table", s.Table, "error", err)
		return nil, databaseError("list", s.Table, err)
	}

	items := rows.Elem()
	hasMore := items.Len() > int(limit)
	if hasMore {
		items = items.Slice(0, int(limit))
	}

	response := &recordcontrolv1.ListResponse{}
	response.Records = make([]*recordcontrolv1.Record, 0, items.Len())
	for i := 0; i < items.Len(); i++ {
		record, err := modelToRecord(items.Index(i), s)
		if err != nil {
			return nil, internalError(err.Error())
		}
		response.Records = append(response.Records, record)
	}

	if offset > 0 && items.Len() > 0 {
		response.PreviousCursor = encodeCursor(maxInt64(0, offset-int64(limit)))
	}
	if hasMore {
		response.NextCursor = encodeCursor(offset + int64(limit))
	}

	slog.DebugContext(ctx, "records listed", "table", s.Table, "count", len(response.Records), "has_next", response.NextCursor != "", "has_previous", response.PreviousCursor != "")
	return response, nil
}

func (m *Module) Tables(
	ctx context.Context,
	_ *recordcontrolv1.TablesRequest,
) (*recordcontrolv1.TablesResponse, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tables := make(
		[]*recordcontrolv1.Table,
		0,
		len(m.tables),
	)

	for _, s := range m.tables {
		fields := make(
			[]string,
			0,
			len(s.Fields),
		)

		for _, field := range s.Fields {
			if field.DBName == "" {
				continue
			}

			fields = append(fields, field.DBName)
		}

		tables = append(
			tables,
			&recordcontrolv1.Table{
				Name:   s.Table,
				Fields: fields,
			},
		)
	}

	sort.Slice(
		tables,
		func(i, j int) bool {
			return tables[i].GetName() < tables[j].GetName()
		},
	)

	slog.DebugContext(
		ctx,
		"record control tables requested",
		"count", len(tables),
	)

	return &recordcontrolv1.TablesResponse{
		Tables: tables,
	}, nil
}

func applyFilter(tx *gorm.DB, s *schema.Schema, filter *recordcontrolv1.Filter) (*gorm.DB, error) {
	if filter == nil {
		return tx, fmt.Errorf("filter cannot be nil")
	}
	field := resolveField(s, filter.GetField())
	if field == nil {
		return tx, fmt.Errorf("unknown filter field %q", filter.GetField())
	}
	column := tx.Statement.Quote(field.DBName)
	value, err := valueToAny(filter.GetValue())
	if err != nil {
		return tx, err
	}
	if value != nil && filter.GetOperator() != recordcontrolv1.Operator_IN && filter.GetOperator() != recordcontrolv1.Operator_NOT_IN && filter.GetOperator() != recordcontrolv1.Operator_IS_NULL && filter.GetOperator() != recordcontrolv1.Operator_IS_NOT_NULL {
		value, err = coerceForField(value, field)
		if err != nil {
			return tx, fmt.Errorf("filter field %q: %w", filter.GetField(), err)
		}
	}

	switch filter.GetOperator() {
	case recordcontrolv1.Operator_EQ:
		if value == nil {
			tx = tx.Where(fmt.Sprintf("%s IS NULL", column))
		} else {
			tx = tx.Where(fmt.Sprintf("%s = ?", column), value)
		}
	case recordcontrolv1.Operator_NE:
		if value == nil {
			tx = tx.Where(fmt.Sprintf("%s IS NOT NULL", column))
		} else {
			tx = tx.Where(fmt.Sprintf("%s <> ?", column), value)
		}
	case recordcontrolv1.Operator_GT:
		tx = tx.Where(fmt.Sprintf("%s > ?", column), value)
	case recordcontrolv1.Operator_GTE:
		tx = tx.Where(fmt.Sprintf("%s >= ?", column), value)
	case recordcontrolv1.Operator_LT:
		tx = tx.Where(fmt.Sprintf("%s < ?", column), value)
	case recordcontrolv1.Operator_LTE:
		tx = tx.Where(fmt.Sprintf("%s <= ?", column), value)
	case recordcontrolv1.Operator_LIKE:
		tx = tx.Where(fmt.Sprintf("%s LIKE ?", column), value)
	case recordcontrolv1.Operator_IS_NULL:
		tx = tx.Where(fmt.Sprintf("%s IS NULL", column))
	case recordcontrolv1.Operator_IS_NOT_NULL:
		tx = tx.Where(fmt.Sprintf("%s IS NOT NULL", column))
	case recordcontrolv1.Operator_IN, recordcontrolv1.Operator_NOT_IN:
		values, ok := value.([]any)
		if !ok {
			return tx, fmt.Errorf("operator %s requires an array value", filter.GetOperator().String())
		}
		if len(values) == 0 {
			return tx, fmt.Errorf("operator %s requires a non-empty array", filter.GetOperator().String())
		}
		convertedValues := make([]any, len(values))
		for i, item := range values {
			converted, err := coerceForField(item, field)
			if err != nil {
				return tx, fmt.Errorf("filter field %q item %d: %w", filter.GetField(), i, err)
			}
			convertedValues[i] = converted
		}
		op := "IN"
		if filter.GetOperator() == recordcontrolv1.Operator_NOT_IN {
			op = "NOT IN"
		}
		tx = tx.Where(fmt.Sprintf("%s %s ?", column, op), convertedValues)
	default:
		return tx, fmt.Errorf("unsupported filter operator %s", filter.GetOperator().String())
	}
	return tx, nil
}

func resolveField(s *schema.Schema, name string) *schema.Field {
	if field := s.FieldsByDBName[name]; field != nil {
		return field
	}
	if field := s.FieldsByName[name]; field != nil {
		return field
	}
	return s.LookUpField(name)
}

func primaryKeyValues(s *schema.Schema, record map[string]any) (map[string]any, error) {
	keys := make(map[string]any, len(s.PrimaryFields))
	for _, field := range s.PrimaryFields {
		value, ok := record[field.DBName]
		if !ok {
			return nil, fmt.Errorf("missing primary key field %q", field.DBName)
		}
		converted, err := coerceForField(value, field)
		if err != nil {
			return nil, fmt.Errorf("primary key %q: %w", field.DBName, err)
		}
		keys[field.DBName] = converted
	}
	return keys, nil
}

func applyPrimaryKeyWhere(tx *gorm.DB, s *schema.Schema, keys map[string]any) (*gorm.DB, error) {
	for _, field := range s.PrimaryFields {
		value, ok := keys[field.DBName]
		if !ok {
			return nil, fmt.Errorf("missing primary key field %q", field.DBName)
		}
		tx = tx.Where(fmt.Sprintf("%s = ?", tx.Statement.Quote(field.DBName)), value)
	}
	return tx, nil
}

func encodeCursor(offset int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(offset, 10)))
}

func decodeCursor(cursor string) (int64, error) {
	if strings.TrimSpace(cursor) == "" {
		return 0, nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, fmt.Errorf("invalid cursor")
	}
	offset, err := strconv.ParseInt(string(decoded), 10, 64)
	if err != nil || offset < 0 {
		return 0, fmt.Errorf("invalid cursor")
	}
	return offset, nil
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
