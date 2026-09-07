package gorment

import (
	"fmt"

	dataqueryv1 "github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1"
	"gorm.io/gorm"
)

type PaginationParams = dataqueryv1.PaginationParams
type PaginationMeta = dataqueryv1.PaginationMeta
type CursorMeta = dataqueryv1.CursorMeta

type QueryMeta struct {
	Pagination *PaginationMeta
	Cursor     *CursorMeta
}

func (q *Query[T]) findPaginated(db *gorm.DB, dest *[]T) *gorm.DB {
	if dest == nil {
		return errDB(db, fmt.Errorf("gorment: dest slice pointer cannot be nil"))
	}
	params := q.pagination
	page := int(params.GetPage())
	limit := int(params.GetLimit())

	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 1000 {
		limit = 1000
	}

	var total int64
	countDB := db.Session(&gorm.Session{}).Order("")
	if err := countDB.Count(&total).Error; err != nil {
		return errDB(db, err)
	}

	result := db.Offset((page - 1) * limit).Limit(limit).Find(dest)
	if result.Error != nil {
		return result
	}

	var totalPages int
	if total > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	} else {
		totalPages = 0
	}

	hasNext := page < totalPages
	hasPrev := page > 1 && total > 0 && page <= totalPages+1

	q.meta = QueryMeta{
		Pagination: &PaginationMeta{
			Page:       int32(page),
			Limit:      int32(limit),
			Total:      total,
			TotalPages: int32(totalPages),
			HasNext:    hasNext,
			HasPrev:    hasPrev,
		},
	}
	return result
}
