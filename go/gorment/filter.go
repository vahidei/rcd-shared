package gorment

import (
	"fmt"
	"reflect"
	"strings"

	dataqueryv1 "github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/gorm"
)

type FilterRule = dataqueryv1.FilterRule
type FilterOperator = dataqueryv1.FilterOperator

// NewFilter creates a *FilterRule for convenient query building.
func NewFilter(field string, op any, value any) *FilterRule {
	var operator dataqueryv1.FilterOperator
	switch v := op.(type) {
	case dataqueryv1.FilterOperator:
		operator = v
	case string:
		operator = parseFilterOperator(v)
	case int32:
		operator = dataqueryv1.FilterOperator(v)
	case int:
		operator = dataqueryv1.FilterOperator(int32(v))
	}

	var pbVal *structpb.Value
	if value != nil {
		norm := normalizeStructValue(value)
		pbVal, _ = structpb.NewValue(norm)
	}

	return &FilterRule{
		Field:    field,
		Operator: operator,
		Value:    pbVal,
	}
}

func applyFilters(db *gorm.DB, rules []*FilterRule) (*gorm.DB, error) {
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		field := normalizeField(rule.GetField())
		if field == "" {
			return db, fmt.Errorf("gorment: invalid filter field %q", rule.GetField())
		}
		opName := filterOperatorToString(rule.GetOperator())
		if opName == "" {
			return db, fmt.Errorf("gorment: unsupported filter operator %v", rule.GetOperator())
		}

		var rawValue any
		if rule.GetValue() != nil {
			rawValue = rule.GetValue().AsInterface()
		}

		quotedField := quoteField(db, field)

		if rawValue == nil && opName == "eq" {
			opName = "is_null"
		} else if rawValue == nil && opName == "neq" {
			opName = "is_not_null"
		}

		switch opName {
		case "eq":
			if s, ok := rawValue.(string); ok {
				db = db.Where("LOWER("+quotedField+") = LOWER(?)", s)
			} else {
				db = db.Where(quotedField+" = ?", rawValue)
			}
		case "neq":
			if s, ok := rawValue.(string); ok {
				db = db.Where("LOWER("+quotedField+") <> LOWER(?)", s)
			} else {
				db = db.Where(quotedField+" <> ?", rawValue)
			}
		case "gt":
			if s, ok := rawValue.(string); ok {
				db = db.Where("LOWER("+quotedField+") > LOWER(?)", s)
			} else {
				db = db.Where(quotedField+" > ?", rawValue)
			}
		case "gte":
			if s, ok := rawValue.(string); ok {
				db = db.Where("LOWER("+quotedField+") >= LOWER(?)", s)
			} else {
				db = db.Where(quotedField+" >= ?", rawValue)
			}
		case "lt":
			if s, ok := rawValue.(string); ok {
				db = db.Where("LOWER("+quotedField+") < LOWER(?)", s)
			} else {
				db = db.Where(quotedField+" < ?", rawValue)
			}
		case "lte":
			if s, ok := rawValue.(string); ok {
				db = db.Where("LOWER("+quotedField+") <= LOWER(?)", s)
			} else {
				db = db.Where(quotedField+" <= ?", rawValue)
			}
		case "in", "not_in":
			values, err := sliceValues(rawValue)
			if err != nil {
				return db, fmt.Errorf("gorment: %s: %w", opName, err)
			}
			if len(values) == 0 {
				if opName == "in" {
					db = db.Where("1 = 0")
				}
				continue
			}
			allStrings := true
			for _, v := range values {
				if _, ok := v.(string); !ok {
					allStrings = false
					break
				}
			}
			if allStrings {
				lowerValues := make([]any, len(values))
				for i, v := range values {
					lowerValues[i] = strings.ToLower(v.(string))
				}
				if opName == "in" {
					db = db.Where("LOWER("+quotedField+") IN ?", lowerValues)
				} else {
					db = db.Where("LOWER("+quotedField+") NOT IN ?", lowerValues)
				}
			} else {
				if opName == "in" {
					db = db.Where(quotedField+" IN ?", values)
				} else {
					db = db.Where(quotedField+" NOT IN ?", values)
				}
			}
		case "between":
			values, err := sliceValues(rawValue)
			if err != nil {
				return db, fmt.Errorf("gorment: between: %w", err)
			}
			if len(values) != 2 {
				return db, fmt.Errorf("gorment: between requires exactly 2 values")
			}
			if v0, ok0 := values[0].(string); ok0 {
				if v1, ok1 := values[1].(string); ok1 {
					db = db.Where("LOWER("+quotedField+") BETWEEN LOWER(?) AND LOWER(?)", v0, v1)
				} else {
					db = db.Where(quotedField+" BETWEEN ? AND ?", values[0], values[1])
				}
			} else {
				db = db.Where(quotedField+" BETWEEN ? AND ?", values[0], values[1])
			}
		case "like":
			value, ok := rawValue.(string)
			if !ok {
				return db, fmt.Errorf("gorment: LIKE requires a string value")
			}

			db = db.Where(quotedField+" ILIKE ?", "%"+value+"%")
		case "is_null":
			db = db.Where(quotedField + " IS NULL")
		case "is_not_null":
			db = db.Where(quotedField + " IS NOT NULL")
		}
	}
	return db, nil
}

func filterOperatorToString(op dataqueryv1.FilterOperator) string {
	switch op {
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_EQ, dataqueryv1.FilterOperator_FILTER_OPERATOR_UNSPECIFIED:
		return "eq"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_NEQ:
		return "neq"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_GT:
		return "gt"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_GTE:
		return "gte"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_LT:
		return "lt"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_LTE:
		return "lte"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_IN:
		return "in"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_NOT_IN:
		return "not_in"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_BETWEEN:
		return "between"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_LIKE:
		return "like"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_IS_NULL:
		return "is_null"
	case dataqueryv1.FilterOperator_FILTER_OPERATOR_IS_NOT_NULL:
		return "is_not_null"
	default:
		return ""
	}
}

func parseFilterOperator(op string) dataqueryv1.FilterOperator {
	normalized := strings.ToLower(strings.TrimSpace(op))
	// Protobuf JSON enum names look like "FILTER_OPERATOR_EQ". Strip that
	// prefix (case-insensitively) so callers can pass "eq", "EQ",
	// "Filter_Operator_Eq", "FILTER_OPERATOR_EQ", etc.
	if strings.HasPrefix(normalized, "filter_operator_") {
		normalized = strings.TrimPrefix(normalized, "filter_operator_")
	}
	switch normalized {
	case "eq":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_EQ
	case "neq":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_NEQ
	case "gt":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_GT
	case "gte":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_GTE
	case "lt":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_LT
	case "lte":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_LTE
	case "in":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_IN
	case "not_in":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_NOT_IN
	case "between":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_BETWEEN
	case "like":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_LIKE
	case "is_null":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_IS_NULL
	case "is_not_null":
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_IS_NOT_NULL
	default:
		return dataqueryv1.FilterOperator_FILTER_OPERATOR_UNSPECIFIED
	}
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

func normalizeStructValue(v any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case []byte:
		return string(x)
	}

	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil
	}
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out[i] = normalizeStructValue(rv.Index(i).Interface())
		}
		return out
	case reflect.Map:
		out := make(map[string]any, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := iter.Key()
			if k.Kind() != reflect.String {
				continue
			}
			out[k.String()] = normalizeStructValue(iter.Value().Interface())
		}
		return out
	}
	return rv.Interface()
}
