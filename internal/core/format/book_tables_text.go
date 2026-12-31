package format

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// CheckTables holds a book read from tables to the two checks the Store's keys
// do not make, as the YAML loader makes them: ids.lock, and the prose lint and
// the terms over the rules' text. It puts the load's findings of one rule, a
// second owner tag's, at that rule's site. l holds the history, which says what a
// migrated statement was, and sites is where each rule is written, by entity
// (rule:<id>). It sets l.Held and adds to l.Findings.
func CheckTables(tree port.Tree, root model.Root, l *Loaded, sites map[string]Site) error {
	for i := range l.Findings {
		if at, ok := sites["rule:"+string(l.Findings[i].of)]; ok {
			l.Findings[i].File, l.Findings[i].Line = at.File, at.Line
		}
	}
	var prose []proseItem
	r := reader{tree: tree, root: root, dir: l.Dir, out: l, ids: map[model.RuleID]string{}, prose: &prose}
	for _, rule := range l.Book.Rules {
		at := sites["rule:"+string(rule.ID)]
		r.ids[rule.ID] = at.File
		text := []string{rule.Statement}
		if x := rule.Reasoning; x != nil {
			text = append(text, x.Definition, strings.Join(x.Pros, "\n"), strings.Join(x.Cons, "\n"))
		}
		for i, t := range text {
			prose = append(prose, proseItem{file: at.File, line: at.Line, text: t, statement: i == 0, rule: rule.ID, origin: rule.Origin})
		}
	}
	r.oldIDs(l.Book.Rules, sites)
	if err := r.lockedIDs(); err != nil {
		return err
	}
	if err := r.unlistedIDs(l.Book.Rules); err != nil {
		return err
	}
	r.lint()
	return nil
}
