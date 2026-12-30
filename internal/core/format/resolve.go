package format

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
)

// Table answers which rule an id or an alias names. It is built once, from the
// rules of a book, and a lookup is one map read. An id is frozen at birth: a
// renumber adds an alias, and every reference to the old id keeps resolving.
type Table struct {
	rules []model.Rule
	at    map[model.RuleID]int
}

// NewTable indexes rules by id and by alias. Where an id or alias is used
// twice the first rule keeps it; a load refuses the second.
func NewTable(rules []model.Rule) *Table {
	t := &Table{rules: rules, at: make(map[model.RuleID]int, len(rules))}
	for i, r := range rules {
		for _, id := range append([]model.RuleID{r.ID}, r.Aliases...) {
			if _, taken := t.at[id]; !taken {
				t.at[id] = i
			}
		}
	}
	return t
}

// Resolve returns the rule that has id as its id or as one of its aliases.
func (t *Table) Resolve(id model.RuleID) (model.Rule, bool) {
	i, ok := t.at[id]
	if !ok {
		return model.Rule{}, false
	}
	return t.rules[i], true
}

// ref is one place that names a rule, kept to be checked once every file is read.
type ref struct {
	id   model.RuleID
	file string
	line int
	what string
}

// checkRuleRefs lists each place that names a rule the book does not have.
func (r reader) checkRuleRefs() {
	t := NewTable(r.out.Book.Rules)
	for _, x := range *r.refs {
		if _, ok := t.Resolve(x.id); !ok {
			r.add(x.file, x.line, fmt.Sprintf("%s names %s, which is no rule's id or alias", x.what, x.id))
		}
	}
}
