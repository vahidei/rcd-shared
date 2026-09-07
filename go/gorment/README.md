# gorment

Thin fluent extensions over GORM v1.30.1 for:

- Pagination
- Cursor pagination
- Multiple filters
- Multiple sorts

Requires Go 1.26.

Example:

```go
gorment.With[User](db).
    Filter(
        gorment.FilterRule{Field: "status", Operator: "eq", Value: "active"},
        gorment.FilterRule{Field: "age", Operator: "gte", Value: 18},
    ).
    SortByString("-created_at,name").
    Paginate(gorment.PaginationParams{Page: 1, PageSize: 10}).
    Find(&users)
```
