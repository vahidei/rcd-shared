package gorment

import (
	"fmt"

	"gorm.io/gorm"
)

type Query[T any] struct {
	db         *gorm.DB
	filters    []*FilterRule
	sorts      []*SortRule
	pagination *PaginationParams
	cursor     *CursorParams
	meta       QueryMeta
}

func With[T any](db *gorm.DB) *Query[T] {
	return &Query[T]{db: db}
}

func (q *Query[T]) clone() *Query[T] {
	if q == nil {
		return &Query[T]{}
	}
	filtersCopy := make([]*FilterRule, len(q.filters))
	copy(filtersCopy, q.filters)

	sortsCopy := make([]*SortRule, len(q.sorts))
	copy(sortsCopy, q.sorts)

	var paginationCopy *PaginationParams
	if q.pagination != nil {
		p := *q.pagination
		paginationCopy = &p
	}

	var cursorCopy *CursorParams
	if q.cursor != nil {
		c := *q.cursor
		cursorCopy = &c
	}

	return &Query[T]{
		db:         q.db,
		filters:    filtersCopy,
		sorts:      sortsCopy,
		pagination: paginationCopy,
		cursor:     cursorCopy,
		meta:       q.meta,
	}
}

func (q *Query[T]) Filter(rules ...*FilterRule) *Query[T] {
	c := q.clone()
	for _, r := range rules {
		if r != nil {
			c.filters = append(c.filters, r)
		}
	}
	return c
}

func (q *Query[T]) Sort(rules ...*SortRule) *Query[T] {
	c := q.clone()
	for _, r := range rules {
		if r != nil {
			c.sorts = append(c.sorts, r)
		}
	}
	return c
}

func (q *Query[T]) SortByString(value string) *Query[T] {
	c := q.clone()
	c.sorts = append(c.sorts, parseSortString(value)...)
	return c
}

func (q *Query[T]) Paginate(params *PaginationParams) *Query[T] {
	c := q.clone()
	if params != nil {
		p := *params
		c.pagination = &p
	} else {
		c.pagination = nil
	}
	c.cursor = nil
	return c
}

func (q *Query[T]) CursorPaginate(params *CursorParams) *Query[T] {
	c := q.clone()
	if params != nil {
		cp := *params
		c.cursor = &cp
	} else {
		c.cursor = nil
	}
	c.pagination = nil
	return c
}

func (q *Query[T]) Find(dest *[]T) *gorm.DB {
	if q == nil || q.db == nil {
		return errDB(nil, fmt.Errorf("gorment: db cannot be nil"))
	}
	if dest == nil {
		return errDB(q.db, fmt.Errorf("gorment: dest slice pointer cannot be nil"))
	}
	db := q.build()
	if db.Error != nil {
		return db
	}
	if q.pagination != nil {
		return q.findPaginated(db, dest)
	}
	if q.cursor != nil {
		return q.findCursorPaginated(db, dest)
	}
	return db.Find(dest)
}

func (q *Query[T]) First(dest *T) *gorm.DB {
	if q == nil || q.db == nil {
		return errDB(nil, fmt.Errorf("gorment: db cannot be nil"))
	}
	if dest == nil {
		return errDB(q.db, fmt.Errorf("gorment: dest pointer cannot be nil"))
	}
	db := q.build()
	if db.Error != nil {
		return db
	}
	return db.First(dest)
}

func (q *Query[T]) Meta() QueryMeta {
	if q == nil {
		return QueryMeta{}
	}
	return q.meta
}

func (q *Query[T]) build() *gorm.DB {
	if q == nil || q.db == nil {
		return errDB(nil, fmt.Errorf("gorment: db cannot be nil"))
	}
	db := q.db.Model(new(T))
	var err error
	db, err = applyFilters(db, q.filters)
	if err != nil {
		return errDB(db, err)
	}
	db, err = applySorts(db, q.sorts)
	if err != nil {
		return errDB(db, err)
	}
	return db
}

func errDB(db *gorm.DB, err error) *gorm.DB {
	if err == nil {
		if db == nil {
			return &gorm.DB{}
		}
		return db
	}
	if db == nil {
		return &gorm.DB{Error: err}
	}
	if db.Error == nil {
		db.Error = err
	} else {
		db.Error = fmt.Errorf("%v; %w", db.Error, err)
	}
	return db
}
