package gorment

import (
	"testing"
)

type TestUser struct {
	ID        uint   `gorm:"primaryKey"`
	Name      string `gorm:"column:name"`
	Age       int
	Status    string
	CreatedAt string
}

func TestQueryImmutability(t *testing.T) {
	q1 := With[TestUser](nil)
	q2 := q1.Filter(FilterRule{Field: "status", Operator: "eq", Value: "active"})

	if len(q1.filters) != 0 {
		t.Errorf("expected q1.filters to be empty, got %d", len(q1.filters))
	}
	if len(q2.filters) != 1 {
		t.Errorf("expected q2.filters to have 1 element, got %d", len(q2.filters))
	}

	q3 := q2.Sort(SortRule{Field: "name", Descending: false})
	if len(q2.sorts) != 0 {
		t.Errorf("expected q2.sorts to be empty, got %d", len(q2.sorts))
	}
	if len(q3.sorts) != 1 {
		t.Errorf("expected q3.sorts to have 1 element, got %d", len(q3.sorts))
	}

	q4 := q3.Paginate(PaginationParams{Page: 1, PageSize: 10})
	if q3.pagination != nil {
		t.Errorf("expected q3.pagination to be nil")
	}
	if q4.pagination == nil {
		t.Errorf("expected q4.pagination to be non-nil")
	}

	q5 := q4.CursorPaginate(CursorParams{Limit: 5})
	if q5.pagination != nil {
		t.Errorf("expected CursorPaginate to clear pagination")
	}
	if q5.cursor == nil {
		t.Errorf("expected q5.cursor to be non-nil")
	}
}

func TestNilDBHandling(t *testing.T) {
	q := With[TestUser](nil)

	var users []TestUser
	res := q.Find(&users)
	if res.Error == nil {
		t.Errorf("expected error when DB is nil")
	}

	var user TestUser
	res = q.First(&user)
	if res.Error == nil {
		t.Errorf("expected error when DB is nil")
	}
}

func TestNilDestHandling(t *testing.T) {
	q := With[TestUser](nil)
	res := q.Find(nil)
	if res.Error == nil {
		t.Errorf("expected error when dest is nil")
	}

	res = q.First(nil)
	if res.Error == nil {
		t.Errorf("expected error when dest is nil")
	}
}

func TestMetaEmpty(t *testing.T) {
	var q *Query[TestUser]
	meta := q.Meta()
	if meta.Pagination != nil || meta.Cursor != nil {
		t.Errorf("expected empty QueryMeta for nil Query pointer")
	}
}
