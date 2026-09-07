package gorment

import (
	"testing"

	dataqueryv1 "github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1"
)

func TestNormalizeField(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"status", "status"},
		{" users.status ", "users.status"},
		{"table.col_name", "table.col_name"},
		{"", ""},
		{"   ", ""},
		{"table..col", ""},
		{"col; DROP TABLE users;", ""},
		{"col' OR '1'='1", ""},
		{"users.status.extra", "users.status.extra"},
	}

	for _, tt := range tests {
		got := normalizeField(tt.input)
		if got != tt.expected {
			t.Errorf("normalizeField(%q) = %q; want %q", tt.input, got, tt.expected)
		}
	}
}

func TestValidIdentifier(t *testing.T) {
	valid := []string{"a", "abc", "User_1", "_column", "t1.c2"}
	invalid := []string{"", "1a", "a-b", "a b", "a;b", "a'b", "a\"b", "a*b"}

	for _, v := range valid {
		if v == "t1.c2" {
			continue // validIdentifier doesn't handle dot, normalizeField splits by dot
		}
		if !validIdentifier(v) {
			t.Errorf("expected validIdentifier(%q) to be true", v)
		}
	}

	for _, inv := range invalid {
		if validIdentifier(inv) {
			t.Errorf("expected validIdentifier(%q) to be false", inv)
		}
	}
}

func TestSliceValues(t *testing.T) {
	// Test slice of ints
	intSlice := []int{1, 2, 3}
	res, err := sliceValues(intSlice)
	if err != nil {
		t.Fatalf("unexpected error for int slice: %v", err)
	}
	if len(res) != 3 || res[0] != 1 || res[1] != 2 || res[2] != 3 {
		t.Errorf("unexpected sliceValues result for int slice: %v", res)
	}

	// Test array of strings
	strArray := [2]string{"a", "b"}
	res, err = sliceValues(strArray)
	if err != nil {
		t.Fatalf("unexpected error for string array: %v", err)
	}
	if len(res) != 2 || res[0] != "a" || res[1] != "b" {
		t.Errorf("unexpected sliceValues result for string array: %v", res)
	}

	// Test pointer to slice
	res, err = sliceValues(&intSlice)
	if err != nil {
		t.Fatalf("unexpected error for pointer to int slice: %v", err)
	}
	if len(res) != 3 {
		t.Errorf("unexpected sliceValues length: %d", len(res))
	}

	// Test non-slice input
	_, err = sliceValues(42)
	if err == nil {
		t.Errorf("expected error for non-slice input")
	}

	// Test nil input
	_, err = sliceValues(nil)
	if err == nil {
		t.Errorf("expected error for nil input")
	}
}

func TestQuoteFieldFallback(t *testing.T) {
	got := quoteField(nil, "users.status")
	expected := "`users`.`status`"
	if got != expected {
		t.Errorf("quoteField fallback = %q; want %q", got, expected)
	}
}

func TestFilterOperatorMapping(t *testing.T) {
	ops := []struct {
		pbOp  dataqueryv1.FilterOperator
		strOp string
	}{
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_EQ, "eq"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_NEQ, "neq"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_GT, "gt"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_GTE, "gte"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_LT, "lt"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_LTE, "lte"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_IN, "in"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_NOT_IN, "not_in"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_BETWEEN, "between"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_LIKE, "like"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_IS_NULL, "is_null"},
		{dataqueryv1.FilterOperator_FILTER_OPERATOR_IS_NOT_NULL, "is_not_null"},
	}

	for _, tt := range ops {
		gotStr := filterOperatorToString(tt.pbOp)
		if gotStr != tt.strOp {
			t.Errorf("filterOperatorToString(%v) = %q; want %q", tt.pbOp, gotStr, tt.strOp)
		}

		gotPb := parseFilterOperator(tt.strOp)
		if gotPb != tt.pbOp {
			t.Errorf("parseFilterOperator(%q) = %v; want %v", tt.strOp, gotPb, tt.pbOp)
		}
	}
}

func TestNewFilter(t *testing.T) {
	f1 := NewFilter("status", "eq", "active")
	if f1.GetField() != "status" || f1.GetOperator() != dataqueryv1.FilterOperator_FILTER_OPERATOR_EQ || f1.GetValue().GetStringValue() != "active" {
		t.Errorf("unexpected NewFilter result for string operator: %+v", f1)
	}

	f2 := NewFilter("age", dataqueryv1.FilterOperator_FILTER_OPERATOR_GTE, 18)
	if f2.GetField() != "age" || f2.GetOperator() != dataqueryv1.FilterOperator_FILTER_OPERATOR_GTE || f2.GetValue().GetNumberValue() != 18 {
		t.Errorf("unexpected NewFilter result for enum operator: %+v", f2)
	}
}
