package coreapi

// A rule is cleared for the whole project by a row of the exemptions file that
// is for the whole project, and each rule so cleared is said.

import (
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// wholeClears are the rules that a row of the exemptions file for the whole
// project stands for, one with no path, "." or "./". A row with any other
// path, one that is no text included, leaves its rule. Each value is what
// stands.
func wholeClears(src fs.FS, today string) map[model.RuleID]string {
	out := map[model.RuleID]string{}
	if data, err := fs.ReadFile(src, project.ExemptionsFile); err == nil {
		eachLive(data, today, func(rule, _ string, row *ordered.Map) {
			if at, set := row.Get("path"); !set || at == "." || at == "./" {
				out[model.RuleID(rule)] = "a row of " + project.ExemptionsFile
			}
		})
	}
	return out
}

// noRow is the lookup that clears no rule, for a list that says what it clears.
func noRow(string) (string, bool) { return "", false }

// rowOf is the lookup of the rules that clears holds.
func rowOf(clears map[model.RuleID]string) func(rule string) (string, bool) {
	return func(rule string) (string, bool) {
		by, ok := clears[model.RuleID(rule)]
		return by, ok
	}
}

// cleared says of a rule that what clears it, if anything does.
func cleared(exempt []string, id model.RuleID, clears map[model.RuleID]string) ([]string, bool) {
	by, ok := clears[id]
	if ok {
		exempt = addNew(exempt, []string{string(id) + " is not judged, and " + by + " stands for it"})
	}
	return exempt, ok
}
