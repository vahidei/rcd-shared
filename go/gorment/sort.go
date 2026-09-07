package gorment

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

type SortRule struct {
	Field      string
	Descending bool
}

func applySorts(db *gorm.DB, rules []SortRule) (*gorm.DB, error) {
	for _, rule := range rules {
		field := normalizeField(rule.Field)
		if field == "" {
			return db, fmt.Errorf("gorment: invalid sort field %q", rule.Field)
		}
		direction := "ASC"
		if rule.Descending {
			direction = "DESC"
		}
		quotedField := quoteField(db, field)
		db = db.Order(quotedField + " " + direction)
	}
	return db, nil
}

func parseSortString(value string) []SortRule {
	var rules []SortRule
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
			rules = append(rules, SortRule{Field: field, Descending: desc})
		}
	}
	return rules
}
