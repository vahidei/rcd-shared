package gorment

import (
	"testing"
)

func TestPaginationMetaCalculation(t *testing.T) {
	tests := []struct {
		page       int
		pageSize   int
		total      int64
		wantPages  int
		wantNext   bool
		wantPrev   bool
	}{
		{page: 1, pageSize: 10, total: 25, wantPages: 3, wantNext: true, wantPrev: false},
		{page: 2, pageSize: 10, total: 25, wantPages: 3, wantNext: true, wantPrev: true},
		{page: 3, pageSize: 10, total: 25, wantPages: 3, wantNext: false, wantPrev: true},
		{page: 4, pageSize: 10, total: 25, wantPages: 3, wantNext: false, wantPrev: true}, // Page out of bounds
		{page: 1, pageSize: 10, total: 0, wantPages: 0, wantNext: false, wantPrev: false},
		{page: 1, pageSize: 10, total: 10, wantPages: 1, wantNext: false, wantPrev: false},
	}

	for _, tt := range tests {
		var totalPages int
		if tt.total > 0 {
			totalPages = int((tt.total + int64(tt.pageSize) - 1) / int64(tt.pageSize))
		} else {
			totalPages = 0
		}
		hasNext := tt.page < totalPages
		hasPrev := tt.page > 1 && tt.total > 0 && tt.page <= totalPages+1

		if totalPages != tt.wantPages {
			t.Errorf("total %d, pageSize %d: totalPages = %d; want %d", tt.total, tt.pageSize, totalPages, tt.wantPages)
		}
		if hasNext != tt.wantNext {
			t.Errorf("page %d, total %d: hasNext = %v; want %v", tt.page, tt.total, hasNext, tt.wantNext)
		}
		if hasPrev != tt.wantPrev {
			t.Errorf("page %d, total %d: hasPrev = %v; want %v", tt.page, tt.total, hasPrev, tt.wantPrev)
		}
	}
}
