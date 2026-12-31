package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// OtherForm is how a project of several rulebooks writes the rule that name
// writes another way (spec 16.3): the first book's with no book before it, a
// later one's as <book>:<id>. "" where name is a rule's own, or names none. A
// bare id that only later books have gives each.
func OtherForm(rules []model.Rule, name string) string {
	if _, ok := ruleNamed(rules, name); ok {
		return ""
	}
	book, id, prefixed := model.RuleID(name).Booked()
	var out []string
	for _, r := range rules {
		_, bare, _ := r.ID.Booked()
		if bare == id && len(r.Books) > 0 && (!prefixed || slices.Contains(r.Books, book)) {
			out = append(out, string(r.ID))
		}
	}
	return strings.Join(out, " or ")
}
