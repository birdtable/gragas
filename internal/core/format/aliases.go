package format

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
)

// oldIDs adds a finding for each old id of rules that is a rule's id too: a
// line that names it would reach the wrong rule. The rest are held as ids from
// here on, so that ids.lock may list them. Each rule of rules has its id in
// r.ids. The first word of an old id is free, so that a whole part can be
// renamed. An old id on two rules is the load's to refuse.
func (r reader) oldIDs(rules []model.Rule, sites map[string]Site) {
	held := map[model.RuleID]model.RuleID{}
	for _, rule := range rules {
		at := sites["rule:"+string(rule.ID)]
		for _, old := range rule.Aliases {
			if _, isID := r.ids[old]; isID {
				r.add(at.File, at.Line, fmt.Sprintf("%s is an old id of %s and the id of a rule: an id is used once, so take it out of aliases", old, rule.ID))
				continue
			}
			held[old] = rule.ID
		}
	}
	for old, id := range held {
		r.ids[old] = r.ids[id]
	}
}
