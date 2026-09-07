package gorment

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type EmbeddedModel struct {
	ID        uint `gorm:"primaryKey"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ComplexUser struct {
	EmbeddedModel
	Name    string `gorm:"column:full_name"`
	Age     int
	Score   float64
	IsAdmin bool
	OrgID   int64 `gorm:"column:org_id"`
}

type CustomPKModel struct {
	Code string `gorm:"primaryKey;column:code"`
	Name string
}

func TestEncodeDecodeCursor(t *testing.T) {
	original := cursorData{
		Values: []any{"2026-01-01T00:00:00Z", 42},
	}

	encoded, err := encodeCursor(original)
	if err != nil {
		t.Fatalf("unexpected error encoding cursor: %v", err)
	}

	decoded, err := decodeCursor(encoded)
	if err != nil {
		t.Fatalf("unexpected error decoding cursor: %v", err)
	}

	if len(decoded.Values) != len(original.Values) {
		t.Fatalf("decoded values length mismatch: got %d, want %d", len(decoded.Values), len(original.Values))
	}

	// Also test padded base64 string fallback
	padded := encoded + "=="
	decodedPadded, err := decodeCursor(padded)
	if err != nil {
		t.Fatalf("unexpected error decoding padded cursor: %v", err)
	}
	if len(decodedPadded.Values) != len(original.Values) {
		t.Fatalf("decoded padded values length mismatch: got %d, want %d", len(decodedPadded.Values), len(original.Values))
	}
}

func TestDecodeCursorInvalid(t *testing.T) {
	invalidCursors := []string{
		"",
		"   ",
		"invalid-base64-!!!",
		"not-json-encoded",
	}
	for _, inv := range invalidCursors {
		_, err := decodeCursor(inv)
		if err == nil {
			t.Errorf("expected error for invalid cursor %q", inv)
		}
	}
}

func TestFieldValueEmbeddedStruct(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	u := ComplexUser{
		EmbeddedModel: EmbeddedModel{
			ID:        100,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Name:    "Alice",
		Age:     30,
		Score:   98.5,
		IsAdmin: true,
		OrgID:   999,
	}

	rv := reflect.ValueOf(u)

	// Test ID from embedded struct
	val, ok := fieldValue(rv, "id")
	if !ok || val != uint(100) {
		t.Errorf("fieldValue('id') = (%v, %v); want (100, true)", val, ok)
	}

	// Test CreatedAt from embedded struct
	val, ok = fieldValue(rv, "created_at")
	if !ok || val != now {
		t.Errorf("fieldValue('created_at') = (%v, %v); want (%v, true)", val, ok, now)
	}

	// Test custom column tag full_name
	val, ok = fieldValue(rv, "full_name")
	if !ok || val != "Alice" {
		t.Errorf("fieldValue('full_name') = (%v, %v); want ('Alice', true)", val, ok)
	}

	// Test Name matching field name
	val, ok = fieldValue(rv, "name")
	if !ok || val != "Alice" {
		t.Errorf("fieldValue('name') = (%v, %v); want ('Alice', true)", val, ok)
	}

	// Test OrgID matching org_id
	val, ok = fieldValue(rv, "org_id")
	if !ok || val != int64(999) {
		t.Errorf("fieldValue('org_id') = (%v, %v); want (999, true)", val, ok)
	}

	// Test non-existent field
	_, ok = fieldValue(rv, "non_existent")
	if ok {
		t.Errorf("expected fieldValue for non_existent to return false")
	}
}

func TestExtractSortValuesPointer(t *testing.T) {
	u := &ComplexUser{
		EmbeddedModel: EmbeddedModel{ID: 50},
		Name:          "Bob",
	}

	sorts := []*SortRule{
		{Field: "id", Descending: false},
		{Field: "name", Descending: true},
	}

	vals, err := extractSortValues(u, sorts)
	if err != nil {
		t.Fatalf("unexpected error extracting sort values: %v", err)
	}
	if len(vals) != 2 || vals[0] != uint(50) || vals[1] != "Bob" {
		t.Errorf("unexpected extracted sort values: %v", vals)
	}
}

func TestCoerceCursorValues(t *testing.T) {
	sorts := []*SortRule{
		{Field: "id"},
		{Field: "created_at"},
		{Field: "score"},
		{Field: "is_admin"},
	}

	rawValues := []any{
		json.Number("1234567890123456789"),
		"2026-09-07T12:00:00Z",
		json.Number("99.5"),
		true,
	}

	coerced, err := coerceCursorValues[ComplexUser](rawValues, sorts)
	if err != nil {
		t.Fatalf("unexpected error coercing cursor values: %v", err)
	}

	if coerced[0] != uint(1234567890123456789) {
		t.Errorf("expected uint 1234567890123456789, got %T (%v)", coerced[0], coerced[0])
	}

	if _, ok := coerced[1].(time.Time); !ok {
		t.Errorf("expected time.Time for created_at, got %T (%v)", coerced[1], coerced[1])
	}

	if coerced[2] != 99.5 {
		t.Errorf("expected float64 99.5, got %T (%v)", coerced[2], coerced[2])
	}

	if coerced[3] != true {
		t.Errorf("expected bool true, got %T (%v)", coerced[3], coerced[3])
	}
}

func TestBuildCursorCondition(t *testing.T) {
	sorts := []*SortRule{
		{Field: "created_at", Descending: true},
		{Field: "id", Descending: false},
	}
	values := []any{"2026-01-01", 42}

	cond, args := buildCursorCondition(nil, sorts, values, false)

	expectedCond := "(`created_at` < ?) OR (`created_at` = ? AND `id` > ?)"
	if cond != expectedCond {
		t.Errorf("buildCursorCondition cond = %q; want %q", cond, expectedCond)
	}
	if len(args) != 3 || args[0] != "2026-01-01" || args[1] != "2026-01-01" || args[2] != 42 {
		t.Errorf("buildCursorCondition args = %v; want ['2026-01-01', '2026-01-01', 42]", args)
	}
}

func TestBuildCursorConditionPrev(t *testing.T) {
	sorts := []*SortRule{
		{Field: "created_at", Descending: true},
		{Field: "id", Descending: false},
	}
	values := []any{"2026-01-01", 42}

	cond, args := buildCursorCondition(nil, sorts, values, true)

	expectedCond := "(`created_at` > ?) OR (`created_at` = ? AND `id` < ?)"
	if cond != expectedCond {
		t.Errorf("buildCursorCondition prev cond = %q; want %q", cond, expectedCond)
	}
	if len(args) != 3 || args[0] != "2026-01-01" || args[1] != "2026-01-01" || args[2] != 42 {
		t.Errorf("buildCursorCondition prev args = %v; want ['2026-01-01', '2026-01-01', 42]", args)
	}
}

func TestBuildCursorConditionWithNull(t *testing.T) {
	sorts := []*SortRule{
		{Field: "deleted_at", Descending: false},
		{Field: "id", Descending: false},
	}
	values := []any{nil, 10}

	cond, args := buildCursorCondition(nil, sorts, values, false)

	if !strings.Contains(cond, "`deleted_at` IS NOT NULL") {
		t.Errorf("expected IS NOT NULL in condition for nil value, got %q", cond)
	}
	if len(args) != 1 || args[0] != 10 {
		t.Errorf("expected 1 arg (10), got %v", args)
	}
}

func TestFindPrimaryKeyOrID(t *testing.T) {
	pk1 := findPrimaryKeyOrID[ComplexUser]()
	if pk1 != "ID" && pk1 != "id" {
		t.Errorf("expected primary key ID or id for ComplexUser, got %q", pk1)
	}

	pk2 := findPrimaryKeyOrID[CustomPKModel]()
	if pk2 != "code" {
		t.Errorf("expected primary key code for CustomPKModel, got %q", pk2)
	}
}

func TestToSnakeCase(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"CreatedAt", "created_at"},
		{"Status", "status"},
		{"ID", "id"},
		{"UserID", "user_id"},
		{"HTTPStatusCode", "http_status_code"},
	}

	for _, tt := range tests {
		got := toSnakeCase(tt.input)
		if got != tt.expected {
			t.Errorf("toSnakeCase(%q) = %q; want %q", tt.input, got, tt.expected)
		}
	}
}
