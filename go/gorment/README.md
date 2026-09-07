# gorment

Thin fluent extensions over GORM v1.30.1 built around the `github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1` contract for:

- Pagination (`PaginationParams`, `PaginationMeta`)
- Cursor pagination (`CursorParams`, `CursorMeta`)
- Filtering (`FilterRule`, `FilterOperator`)
- Sorting (`SortRule`)

Requires Go 1.26.

## Usage Example

```go
import (
    "github.com/vahidei/rcd-shared/go/gorment"
    dataqueryv1 "github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1"
)

// Direct usage with protobuf request objects from gRPC handlers:
gorment.With[User](db).
    Filter(req.GetFilters()...).
    Sort(req.GetSorts()...).
    Paginate(req.GetPagination()).
    Find(&users)

// Manually constructing queries:
gorment.With[User](db).
    Filter(
        gorment.NewFilter("status", "eq", "active"),
        gorment.NewFilter("age", dataqueryv1.FilterOperator_FILTER_OPERATOR_GTE, 18),
    ).
    SortByString("-created_at,name").
    Paginate(&dataqueryv1.PaginationParams{Page: 1, Limit: 10}).
    Find(&users)
```
