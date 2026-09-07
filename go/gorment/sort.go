package gorment

import (
	"fmt"
	"strings"

	dataqueryv1 "github.com/vahidei/rcd-contracts/gen/go/api/data_query/v1"
	"gorm.io/gorm"
)

type SortRule = dataqueryv1.SortRule

func applySorts(db *gorm.DB, rules []*SortRule) (*gorm.DB, error) {
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		field := normalizeField(rule.GetField())
		if field == "" {
			return db, fmt.Errorf("gorment: invalid sort field %q", rule.GetField())
		}
		direction := "ASC"
		if rule.GetDescending() {
			direction = "DESC"
		}
		quotedField := quoteField(db, field)
		db = db.Order(quotedField + " " + direction)
	}
	return db, nil
}

func parseSortString(value string) []*SortRule {
	var rules []*SortRule
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		desc := false
		if strings.HasPrefix(item, "-") {
			desc = true
			item = strings.TrimPrefix(item, "-")
		} else if strings.HasPrefix(item, "+") {
			item = strings.TrimPrefix(item, "+")
		}
		field := strings.TrimSpace(item)
		if field != "" {
			rules = append(rules, &SortRule{Field: field, Descending: desc})
		}
	}
	return rules
}
