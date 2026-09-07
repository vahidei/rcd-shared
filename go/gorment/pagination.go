package gorment

import (
	"fmt"

	"gorm.io/gorm"
)

type PaginationParams struct {
	Page  int
	Limit int
}

type PaginationMeta struct {
	Page       int
	Limit      int
	Total      int64
	TotalPages int
	HasNext    bool
	HasPrev    bool
}

type CursorMeta struct {
	NextCursor string `json:"next_cursor,omitempty"`
	PrevCursor string `json:"prev_cursor,omitempty"`
	HasNext    bool   `json:"has_next"`
	HasPrev    bool   `json:"has_prev"`
}

type QueryMeta struct {
	Pagination *PaginationMeta
	Cursor     *CursorMeta
}

func (q *Query[T]) findPaginated(db *gorm.DB, dest *[]T) *gorm.DB {
	if dest == nil {
		return errDB(db, fmt.Errorf("gorment: dest slice pointer cannot be nil"))
	}
	params := *q.pagination
	if params.Page < 1 {
		params.Page = 1
	}
	if params.Limit < 1 {
		params.Limit = 20
	}
	if params.Limit > 1000 {
		params.Limit = 1000
	}

	var total int64
	countDB := db.Session(&gorm.Session{}).Order("")
	if err := countDB.Count(&total).Error; err != nil {
		return errDB(db, err)
	}

	result := db.Offset((params.Page - 1) * params.Limit).Limit(params.Limit).Find(dest)
	if result.Error != nil {
		return result
	}

	var totalPages int
	if total > 0 {
		totalPages = int((total + int64(params.Limit) - 1) / int64(params.Limit))
	} else {
		totalPages = 0
	}

	hasNext := params.Page < totalPages
	hasPrev := params.Page > 1 && total > 0 && params.Page <= totalPages+1

	q.meta = QueryMeta{
		Pagination: &PaginationMeta{
			Page:       params.Page,
			Limit:      params.Limit,
			Total:      total,
			TotalPages: totalPages,
			HasNext:    hasNext,
			HasPrev:    hasPrev,
		},
	}
	return result
}
