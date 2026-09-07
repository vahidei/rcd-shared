package gorment

import (
	"fmt"
	"reflect"
	"strings"

	"gorm.io/gorm"
)

type FilterRule struct {
	Field    string
	Operator string
	Value    any
}

var supportedOperators = map[string]struct{}{
	"eq": {}, "neq": {}, "gt": {}, "gte": {}, "lt": {}, "lte": {},
	"in": {}, "not_in": {}, "between": {}, "like": {}, "is_null": {}, "is_not_null": {},
}

func applyFilters(db *gorm.DB, rules []FilterRule) (*gorm.DB, error) {
	for _, rule := range rules {
		field := normalizeField(rule.Field)
		if field == "" {
			return db, fmt.Errorf("gorment: invalid filter field %q", rule.Field)
		}
		op := strings.ToLower(strings.TrimSpace(rule.Operator))
		if _, ok := supportedOperators[op]; !ok {
			return db, fmt.Errorf("gorment: unsupported filter operator %q", rule.Operator)
		}

		quotedField := quoteField(db, field)

		if rule.Value == nil && op == "eq" {
			op = "is_null"
		} else if rule.Value == nil && op == "neq" {
			op = "is_not_null"
		}

		switch op {
		case "eq":
			db = db.Where(quotedField+" = ?", rule.Value)
		case "neq":
			db = db.Where(quotedField+" <> ?", rule.Value)
		case "gt":
			db = db.Where(quotedField+" > ?", rule.Value)
		case "gte":
			db = db.Where(quotedField+" >= ?", rule.Value)
		case "lt":
			db = db.Where(quotedField+" < ?", rule.Value)
		case "lte":
			db = db.Where(quotedField+" <= ?", rule.Value)
		case "in", "not_in":
			values, err := sliceValues(rule.Value)
			if err != nil {
				return db, fmt.Errorf("gorment: %s: %w", op, err)
			}
			if len(values) == 0 {
				if op == "in" {
					db = db.Where("1 = 0")
				}
				continue
			}
			if op == "in" {
				db = db.Where(quotedField+" IN ?", values)
			} else {
				db = db.Where(quotedField+" NOT IN ?", values)
			}
		case "between":
			values, err := sliceValues(rule.Value)
			if err != nil {
				return db, fmt.Errorf("gorment: between: %w", err)
			}
			if len(values) != 2 {
				return db, fmt.Errorf("gorment: between requires exactly 2 values")
			}
			db = db.Where(quotedField+" BETWEEN ? AND ?", values[0], values[1])
		case "like":
			db = db.Where(quotedField+" LIKE ?", rule.Value)
		case "is_null":
			db = db.Where(quotedField + " IS NULL")
		case "is_not_null":
			db = db.Where(quotedField + " IS NOT NULL")
		}
	}
	return db, nil
}

func quoteField(db *gorm.DB, field string) string {
	if db != nil && db.Statement != nil {
		return db.Statement.Quote(field)
	}
	parts := strings.Split(field, ".")
	for i, part := range parts {
		parts[i] = "`" + part + "`"
	}
	return strings.Join(parts, ".")
}

func normalizeField(field string) string {
	field = strings.TrimSpace(field)
	if field == "" {
		return ""
	}
	parts := strings.Split(field, ".")
	for _, part := range parts {
		if !validIdentifier(part) {
			return ""
		}
	}
	return field
}

func validIdentifier(v string) bool {
	if v == "" {
		return false
	}
	for i, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func sliceValues(value any) ([]any, error) {
	if value == nil {
		return nil, fmt.Errorf("value must be a slice or array")
	}
	rv := reflect.ValueOf(value)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, fmt.Errorf("value must be a slice or array")
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, fmt.Errorf("value must be a slice or array")
	}
	values := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		values[i] = rv.Index(i).Interface()
	}
	return values, nil
}
