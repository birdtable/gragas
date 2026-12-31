// What a plugin answers it can't do of a change: it counts as one that could
// not be made only where a change was asked.

package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// notAsked stands before either word, in what a build's answer is kept as, where
// no change was asked of the rule: it is said, and neither ends a check nor
// refuses a write.
const notAsked = "unasked "

// askedChanged records for tool the rules rows asks a changed value for, and
// each rule of packages that shares a key with one of them.
func (to *toPlace) askedChanged(tool string, packages []plugin.BuildPackage, rows []plugin.RuleChange) {
	for _, row := range rows {
		if to.changing == nil {
			to.changing = map[string]map[string]bool{}
		}
		if to.changing[tool] == nil {
			to.changing[tool] = map[string]bool{}
		}
		to.changing[tool][row.Rule] = true
		for _, pkg := range packages {
			for _, e := range pkg.Entries {
				if e.Key != row.Key {
					continue
				}
				for _, rule := range e.Rules {
					to.changing[tool][rule] = true
				}
			}
		}
	}
}

// judgedUndone is rows, what the build of tool answered it can't do, with each
// answer to a change that was not asked marked as one.
func (to *toPlace) judgedUndone(tool string, rows []plugin.NotDone) []plugin.NotDone {
	out := slices.Clone(rows)
	for i, n := range out {
		if (n.What == cantChange || n.What == cantChangeFolder) && !to.changing[tool][n.Rule] {
			out[i].What = notAsked + n.What
		}
	}
	return out
}
