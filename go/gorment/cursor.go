package gorment

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	dataqueryv1 "github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1"
	"gorm.io/gorm"
)

type CursorParams = dataqueryv1.CursorParams

type cursorData struct {
	Values []any `json:"values"`
}

func (q *Query[T]) findCursorPaginated(db *gorm.DB, dest *[]T) *gorm.DB {
	if dest == nil {
		return errDB(db, fmt.Errorf("gorment: dest slice pointer cannot be nil"))
	}
	params := q.cursor
	limit := int(params.GetLimit())
	if limit < 1 {
		limit = 20
	}
	if limit > 1000 {
		limit = 1000
	}

	isPrev := params.GetIsPrev()
	cursorStr := params.GetCursor()

	sorts := make([]*SortRule, len(q.sorts))
	copy(sorts, q.sorts)

	pkField := findPrimaryKeyOrID[T]()

	if len(sorts) == 0 {
		sorts = []*SortRule{{Field: pkField, Descending: false}}
	} else {
		hasPK := false
		for _, s := range sorts {
			if strings.EqualFold(s.GetField(), pkField) || strings.EqualFold(s.GetField(), "id") {
				hasPK = true
				break
			}
		}
		if !hasPK && pkField != "" {
			sorts = append(sorts, &SortRule{Field: pkField, Descending: false})
		}
	}

	querySorts := sorts
	if isPrev {
		querySorts = invertSorts(sorts)
	}

	var err error
	db, err = applySorts(db, querySorts)
	if err != nil {
		return errDB(db, err)
	}

	if cursorStr != "" {
		cur, err := decodeCursor(cursorStr)
		if err != nil {
			return errDB(db, err)
		}
		if len(cur.Values) != len(sorts) {
			return errDB(db, fmt.Errorf("gorment: cursor contains %d values, expected %d", len(cur.Values), len(sorts)))
		}

		coercedValues, err := coerceCursorValues[T](cur.Values, sorts)
		if err != nil {
			return errDB(db, err)
		}

		condition, values := buildCursorCondition(db, sorts, coercedValues, isPrev)
		db = db.Where(condition, values...)
	}

	rows := make([]T, 0, limit+1)
	result := db.Limit(limit + 1).Find(&rows)
	if result.Error != nil {
		return result
	}

	var hasNext, hasPrev bool
	if isPrev {
		hasPrev = len(rows) > limit
		hasNext = cursorStr != ""
		if hasPrev {
			rows = rows[:limit]
		}
		reverseSlice(rows)
	} else {
		hasNext = len(rows) > limit
		hasPrev = cursorStr != ""
		if hasNext {
			rows = rows[:limit]
		}
	}

	*dest = rows

	var nextCursor, prevCursor string
	if len(rows) > 0 {
		if hasNext {
			nextValues, err := extractSortValues(rows[len(rows)-1], sorts)
			if err != nil {
				return errDB(result, err)
			}
			nextCursor, err = encodeCursor(cursorData{Values: nextValues})
			if err != nil {
				return errDB(result, err)
			}
		}
		if hasPrev {
			prevValues, err := extractSortValues(rows[0], sorts)
			if err != nil {
				return errDB(result, err)
			}
			prevCursor, err = encodeCursor(cursorData{Values: prevValues})
			if err != nil {
				return errDB(result, err)
			}
		}
	}

	q.meta = QueryMeta{
		Cursor: &CursorMeta{
			NextCursor: nextCursor,
			PrevCursor: prevCursor,
			HasNext:    hasNext,
			HasPrev:    hasPrev,
		},
	}
	return result
}

func invertSorts(sorts []*SortRule) []*SortRule {
	inverted := make([]*SortRule, len(sorts))
	for i, s := range sorts {
		field := ""
		desc := false
		if s != nil {
			field = s.GetField()
			desc = !s.GetDescending()
		}
		inverted[i] = &SortRule{
			Field:      field,
			Descending: desc,
		}
	}
	return inverted
}

func reverseSlice[T any](s []T) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func buildCursorCondition(db *gorm.DB, sorts []*SortRule, values []any, isPrev bool) (string, []any) {
	parts := make([]string, 0, len(sorts))
	args := make([]any, 0, len(sorts))
	for i := range sorts {
		desc := sorts[i].GetDescending()
		if isPrev {
			desc = !desc
		}
		cmp := ">"
		if desc {
			cmp = "<"
		}
		conditions := make([]string, 0, i+1)
		for j := 0; j < i; j++ {
			qField := quoteField(db, sorts[j].GetField())
			if values[j] == nil {
				conditions = append(conditions, qField+" IS NULL")
			} else {
				conditions = append(conditions, qField+" = ?")
			}
		}

		qFieldI := quoteField(db, sorts[i].GetField())
		if values[i] == nil {
			if cmp == ">" {
				conditions = append(conditions, qFieldI+" IS NOT NULL")
			} else {
				conditions = append(conditions, "1 = 0")
			}
		} else {
			conditions = append(conditions, qFieldI+" "+cmp+" ?")
		}

		parts = append(parts, "("+strings.Join(conditions, " AND ")+")")

		for j := 0; j <= i; j++ {
			if values[j] != nil {
				args = append(args, values[j])
			}
		}
	}
	return strings.Join(parts, " OR "), args
}

func encodeCursor(c cursorData) (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}

func decodeCursor(value string) (cursorData, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return cursorData{}, fmt.Errorf("gorment: invalid cursor")
	}
	cleanValue := strings.TrimRight(value, "=")
	data, err := base64.RawURLEncoding.DecodeString(cleanValue)
	if err != nil {
		data, err = base64.StdEncoding.DecodeString(value)
		if err != nil {
			return cursorData{}, fmt.Errorf("gorment: invalid cursor")
		}
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var c cursorData
	if err := decoder.Decode(&c); err != nil {
		return cursorData{}, fmt.Errorf("gorment: invalid cursor")
	}
	return c, nil
}

func findPrimaryKeyOrID[T any]() string {
	var zero T
	t := reflect.TypeOf(zero)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return "id"
	}
	if pk := findPKField(t); pk != "" {
		return pk
	}
	return "id"
}

func findPKField(t reflect.Type) string {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if sf.PkgPath != "" && !sf.Anonymous {
			continue
		}
		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			if pk := findPKField(sf.Type); pk != "" {
				return pk
			}
			continue
		}
		tag := sf.Tag.Get("gorm")
		if tag != "" {
			for _, option := range strings.Split(tag, ";") {
				option = strings.TrimSpace(option)
				if strings.EqualFold(option, "primaryKey") || strings.EqualFold(option, "primary_key") {
					if col := extractColumnTag(tag); col != "" {
						return col
					}
					return toSnakeCase(sf.Name)
				}
			}
		}
		if strings.EqualFold(sf.Name, "id") {
			return toSnakeCase(sf.Name)
		}
	}
	return ""
}

func extractColumnTag(gormTag string) string {
	for _, option := range strings.Split(gormTag, ";") {
		option = strings.TrimSpace(option)
		if strings.HasPrefix(strings.ToLower(option), "column:") {
			return strings.TrimPrefix(option, option[:7])
		}
	}
	return ""
}

func coerceCursorValues[T any](rawValues []any, sorts []*SortRule) ([]any, error) {
	var zero T
	t := reflect.TypeOf(zero)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return rawValues, nil
	}

	result := make([]any, len(rawValues))
	for i, s := range sorts {
		val := rawValues[i]
		if val == nil {
			result[i] = nil
			continue
		}
		fieldName := s.GetField()
		fieldType, ok := getFieldType(t, fieldName)
		if !ok {
			result[i] = val
			continue
		}

		coerced, err := coerceValue(val, fieldType)
		if err != nil {
			return nil, fmt.Errorf("gorment: invalid cursor value for field %q: %w", fieldName, err)
		}
		result[i] = coerced
	}
	return result, nil
}

func getFieldType(t reflect.Type, fieldName string) (reflect.Type, bool) {
	target := strings.ToLower(fieldName)
	targetNoUnderscores := strings.ReplaceAll(target, "_", "")

	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if sf.PkgPath != "" && !sf.Anonymous {
			continue
		}
		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			if ft, ok := getFieldType(sf.Type, fieldName); ok {
				return ft, true
			}
			continue
		}
		column := sf.Tag.Get("gorm")
		if column != "" {
			for _, option := range strings.Split(column, ";") {
				option = strings.TrimSpace(option)
				if strings.HasPrefix(strings.ToLower(option), "column:") {
					colName := strings.TrimPrefix(option, option[:7])
					if strings.EqualFold(colName, target) {
						return sf.Type, true
					}
				}
			}
		}
		sfNameNoUnderscores := strings.ReplaceAll(strings.ToLower(sf.Name), "_", "")
		if strings.EqualFold(sf.Name, fieldName) || sfNameNoUnderscores == targetNoUnderscores || strings.EqualFold(toSnakeCase(sf.Name), target) {
			return sf.Type, true
		}
	}
	return nil, false
}

func coerceValue(val any, targetType reflect.Type) (any, error) {
	for targetType.Kind() == reflect.Pointer {
		targetType = targetType.Elem()
	}

	if targetType == reflect.TypeOf(time.Time{}) {
		strVal, ok := val.(string)
		if !ok {
			return val, nil
		}
		formats := []string{
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05",
			"2006-01-02",
		}
		for _, f := range formats {
			if parsed, err := time.Parse(f, strVal); err == nil {
				return parsed, nil
			}
		}
		return nil, fmt.Errorf("cannot parse time string %q", strVal)
	}

	switch targetType.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		switch v := val.(type) {
		case json.Number:
			n, err := v.Int64()
			if err != nil {
				f, err2 := v.Float64()
				if err2 != nil {
					return nil, err
				}
				n = int64(f)
			}
			return convertIntKind(n, targetType.Kind()), nil
		case float64:
			return convertIntKind(int64(v), targetType.Kind()), nil
		case string:
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return nil, err
			}
			return convertIntKind(n, targetType.Kind()), nil
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		switch v := val.(type) {
		case json.Number:
			n, err := strconv.ParseUint(v.String(), 10, 64)
			if err != nil {
				f, err2 := v.Float64()
				if err2 != nil {
					return nil, err
				}
				n = uint64(f)
			}
			return convertUintKind(n, targetType.Kind()), nil
		case float64:
			return convertUintKind(uint64(v), targetType.Kind()), nil
		case string:
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				return nil, err
			}
			return convertUintKind(n, targetType.Kind()), nil
		}
	case reflect.Float32, reflect.Float64:
		switch v := val.(type) {
		case json.Number:
			f, err := v.Float64()
			if err != nil {
				return nil, err
			}
			if targetType.Kind() == reflect.Float32 {
				return float32(f), nil
			}
			return f, nil
		case float64:
			if targetType.Kind() == reflect.Float32 {
				return float32(v), nil
			}
			return v, nil
		case string:
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return nil, err
			}
			if targetType.Kind() == reflect.Float32 {
				return float32(f), nil
			}
			return f, nil
		}
	case reflect.String:
		if s, ok := val.(string); ok {
			return s, nil
		}
		if n, ok := val.(json.Number); ok {
			return n.String(), nil
		}
		return fmt.Sprintf("%v", val), nil
	case reflect.Bool:
		if b, ok := val.(bool); ok {
			return b, nil
		}
		if s, ok := val.(string); ok {
			return strconv.ParseBool(s)
		}
	}

	return val, nil
}

func convertIntKind(n int64, kind reflect.Kind) any {
	switch kind {
	case reflect.Int:
		return int(n)
	case reflect.Int8:
		return int8(n)
	case reflect.Int16:
		return int16(n)
	case reflect.Int32:
		return int32(n)
	case reflect.Int64:
		return n
	default:
		return n
	}
}

func convertUintKind(n uint64, kind reflect.Kind) any {
	switch kind {
	case reflect.Uint:
		return uint(n)
	case reflect.Uint8:
		return uint8(n)
	case reflect.Uint16:
		return uint16(n)
	case reflect.Uint32:
		return uint32(n)
	case reflect.Uint64:
		return n
	default:
		return n
	}
}

func extractSortValues[T any](record T, sorts []*SortRule) ([]any, error) {
	rv := reflect.ValueOf(record)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, fmt.Errorf("gorment: cannot extract cursor from nil record")
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil, fmt.Errorf("gorment: cursor requires a struct model")
	}
	values := make([]any, len(sorts))
	for i, sort := range sorts {
		value, ok := fieldValue(rv, sort.GetField())
		if !ok {
			return nil, fmt.Errorf("gorment: cannot find field %q in model", sort.GetField())
		}
		values[i] = value
	}
	return values, nil
}

func fieldValue(v reflect.Value, field string) (any, bool) {
	target := strings.ToLower(field)
	targetNoUnderscores := strings.ReplaceAll(target, "_", "")
	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		fv := v.Field(i)

		if sf.PkgPath != "" && !sf.Anonymous {
			continue
		}

		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			if val, ok := fieldValue(fv, field); ok {
				return val, true
			}
			continue
		}

		if sf.Anonymous && sf.Type.Kind() == reflect.Pointer && sf.Type.Elem().Kind() == reflect.Struct {
			if !fv.IsNil() {
				if val, ok := fieldValue(fv.Elem(), field); ok {
					return val, true
				}
			}
			continue
		}

		column := sf.Tag.Get("gorm")
		if column != "" {
			for _, option := range strings.Split(column, ";") {
				option = strings.TrimSpace(option)
				if strings.HasPrefix(strings.ToLower(option), "column:") {
					colName := strings.TrimPrefix(option, option[:7])
					if strings.EqualFold(colName, target) {
						return extractFieldValue(fv), true
					}
				}
			}
		}

		sfNameNoUnderscores := strings.ReplaceAll(strings.ToLower(sf.Name), "_", "")
		if strings.EqualFold(sf.Name, field) || sfNameNoUnderscores == targetNoUnderscores || strings.EqualFold(toSnakeCase(sf.Name), target) {
			return extractFieldValue(fv), true
		}
	}
	return nil, false
}

func extractFieldValue(fv reflect.Value) any {
	for fv.Kind() == reflect.Pointer {
		if fv.IsNil() {
			return nil
		}
		fv = fv.Elem()
	}
	return fv.Interface()
}

func toSnakeCase(value string) string {
	var b strings.Builder
	for i, r := range value {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				prev := rune(value[i-1])
				if prev >= 'a' && prev <= 'z' {
					b.WriteByte('_')
				} else if i+1 < len(value) {
					next := rune(value[i+1])
					if next >= 'a' && next <= 'z' {
						b.WriteByte('_')
					}
				}
			}
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
