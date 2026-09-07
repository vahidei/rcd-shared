package gorment

import (
	"reflect"
	"testing"
)

func TestParseSortString(t *testing.T) {
	tests := []struct {
		input    string
		expected []*SortRule
	}{
		{
			input: "-created_at,name",
			expected: []*SortRule{
				{Field: "created_at", Descending: true},
				{Field: "name", Descending: false},
			},
		},
		{
			input: " - created_at , + name ",
			expected: []*SortRule{
				{Field: "created_at", Descending: true},
				{Field: "name", Descending: false},
			},
		},
		{
			input:    "",
			expected: nil,
		},
		{
			input:    ",,,",
			expected: nil,
		},
		{
			input: "+status,-age",
			expected: []*SortRule{
				{Field: "status", Descending: false},
				{Field: "age", Descending: true},
			},
		},
	}

	for _, tt := range tests {
		got := parseSortString(tt.input)
		if !reflect.DeepEqual(got, tt.expected) {
			t.Errorf("parseSortString(%q) = %+v; want %+v", tt.input, got, tt.expected)
		}
	}
}

func TestApplySortsInvalidField(t *testing.T) {
	rules := []*SortRule{{Field: "col; DROP TABLE"}}
	_, err := applySorts(nil, rules)
	if err == nil {
		t.Errorf("expected error when applying invalid sort field")
	}
}
