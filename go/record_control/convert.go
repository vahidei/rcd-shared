package record_control

import (
	"context"
	"database/sql/driver"
	"fmt"
	"reflect"
	"strconv"
	"time"

	recordcontrolv1 "github.com/vahidei/rcd-contracts/gen/go/api/record_control/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func protoRecordToMap(record *recordcontrolv1.Record) (map[string]any, error) {
	out := make(map[string]any)
	if record == nil {
		return out, nil
	}
	for name, value := range record.GetFields() {
		v, err := valueToAny(value)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", name, err)
		}
		out[name] = v
	}
	return out, nil
}

func valueToAny(v *structpb.Value) (any, error) {
	if v == nil {
		return nil, nil
	}
	return v.AsInterface(), nil
}

func modelToRecord(model reflect.Value, s *schema.Schema) (*recordcontrolv1.Record, error) {
	if model.Kind() == reflect.Pointer {
		if model.IsNil() {
			return nil, nil
		}
		model = model.Elem()
	}
	fields := make(map[string]*structpb.Value, len(s.FieldsByDBName))
	ctx := context.Background()
	for _, field := range s.Fields {
		if !field.Readable || field.DBName == "" {
			continue
		}
		value, zero := field.ValueOf(ctx, model)
		if zero && !field.PrimaryKey {
			// Keep zero values when they are explicitly stored by the database/model.
			// Field.ValueOf returning zero is not enough to omit a record field.
		}
		converted, err := toStructValue(value)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", field.DBName, err)
		}
		fields[field.DBName] = converted
	}
	return &recordcontrolv1.Record{Fields: fields}, nil
}

func toStructValue(v any) (*structpb.Value, error) {
	v = normalizeValue(v)
	return structpb.NewValue(v)
}

func normalizeValue(v any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	case []byte:
		return string(x)
	case driver.Valuer:
		if value, err := x.Value(); err == nil {
			return normalizeValue(value)
		}
	case fmt.Stringer:
		// Avoid turning common primitive aliases into strings unnecessarily.
		rv := reflect.ValueOf(v)
		switch rv.Kind() {
		case reflect.String:
			return rv.String()
		}
		return x.String()
	}

	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil
	}
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		return normalizeValue(rv.Elem().Interface())
	}
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = normalizeValue(rv.Index(i).Interface())
		}
		return out
	}
	if rv.Kind() == reflect.Map {
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := iter.Key()
			if k.Kind() != reflect.String {
				continue
			}
			out[k.String()] = normalizeValue(iter.Value().Interface())
		}
		return out
	}
	return v
}

func setModelFields(ctx context.Context, model reflect.Value, s *schema.Schema, record map[string]any, allowUnknown bool) error {
	if model.Kind() != reflect.Pointer || model.IsNil() {
		return fmt.Errorf("model destination must be a non-nil pointer")
	}
	for column, raw := range record {
		field := s.FieldsByDBName[column]
		if field == nil {
			if allowUnknown {
				continue
			}
			return fmt.Errorf("unknown column %q for table %q", column, s.Table)
		}
		if !field.Creatable && !field.Updatable && !field.PrimaryKey {
			continue
		}
		if err := field.Set(ctx, model, raw); err != nil {
			converted, convErr := coerceValue(raw, field.IndirectFieldType)
			if convErr != nil {
				return fmt.Errorf("set column %q: %w", column, err)
			}
			if err2 := field.Set(ctx, model, converted); err2 != nil {
				return fmt.Errorf("set column %q: %w", column, err2)
			}
		}
	}
	return nil
}

func coerceForField(v any, field *schema.Field) (any, error) {
	if v == nil {
		return nil, nil
	}
	target := field.IndirectFieldType
	if target == nil {
		return v, nil
	}
	// Let GORM handle custom serializers, Scanner/Valuer implementations,
	// and its built-in field types first through Field.Set callers. For map
	// updates we still need a predictable scalar coercion.
	if target == reflect.TypeOf(time.Time{}) {
		switch x := v.(type) {
		case time.Time:
			return x, nil
		case string:
			tm, err := time.Parse(time.RFC3339Nano, x)
			if err != nil {
				return nil, fmt.Errorf("invalid time value %q", x)
			}
			return tm, nil
		}
	}
	return coerceValue(v, target)
}

func coerceValue(v any, target reflect.Type) (any, error) {
	if v == nil {
		return nil, nil
	}
	if target.Kind() == reflect.Pointer {
		value, err := coerceValue(v, target.Elem())
		if err != nil {
			return nil, err
		}
		rv := reflect.New(target.Elem())
		sv, ok := valueToReflect(value, target.Elem())
		if !ok {
			return nil, fmt.Errorf("cannot convert %T to %s", v, target)
		}
		rv.Elem().Set(sv)
		return rv.Interface(), nil
	}
	rv, ok := valueToReflect(v, target)
	if !ok {
		return nil, fmt.Errorf("cannot convert %T to %s", v, target)
	}
	return rv.Interface(), nil
}

func valueToReflect(v any, target reflect.Type) (reflect.Value, bool) {
	if v == nil {
		return reflect.Zero(target), target.Kind() == reflect.Interface || target.Kind() == reflect.Pointer || target.Kind() == reflect.Map || target.Kind() == reflect.Slice
	}
	if target.Kind() == reflect.Interface {
		return reflect.ValueOf(v), true
	}
	switch target.Kind() {
	case reflect.String:
		if s, ok := v.(string); ok {
			return reflect.ValueOf(s).Convert(target), true
		}
		return reflect.ValueOf(fmt.Sprint(v)).Convert(target), true
	case reflect.Bool:
		b, err := strconv.ParseBool(fmt.Sprint(v))
		return reflect.ValueOf(b).Convert(target), err == nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if err != nil {
			return reflect.Value{}, false
		}
		rv := reflect.New(target).Elem()
		rv.SetInt(int64(f))
		return rv, true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		f, err := strconv.ParseUint(fmt.Sprint(v), 10, 64)
		if err != nil {
			return reflect.Value{}, false
		}
		rv := reflect.New(target).Elem()
		rv.SetUint(f)
		return rv, true
	case reflect.Float32, reflect.Float64:
		f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if err != nil {
			return reflect.Value{}, false
		}
		rv := reflect.New(target).Elem()
		rv.SetFloat(f)
		return rv, true
	case reflect.Slice:
		if target.Elem().Kind() == reflect.Uint8 {
			if s, ok := v.(string); ok {
				return reflect.ValueOf([]byte(s)).Convert(target), true
			}
		}
	}
	rv := reflect.ValueOf(v)
	if rv.IsValid() && rv.Type().AssignableTo(target) {
		return rv, true
	}
	if rv.IsValid() && rv.Type().ConvertibleTo(target) {
		return rv.Convert(target), true
	}
	return reflect.Value{}, false
}

func keyMap(s *schema.Schema, values map[string]any) (map[string]any, error) {
	keys := make(map[string]any, len(s.PrimaryFields))
	for _, field := range s.PrimaryFields {
		value, ok := values[field.DBName]
		if !ok {
			return nil, fmt.Errorf("missing primary key field %q", field.DBName)
		}
		keys[field.DBName] = value
	}
	return keys, nil
}

func applyKeyWhere(db *gorm.DB, s *schema.Schema, values map[string]any) (*gorm.DB, error) {
	keys, err := keyMap(s, values)
	if err != nil {
		return nil, err
	}
	return db.Where(keys), nil
}
