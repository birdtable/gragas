package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// switched adds the findings of the linters head switches off, and, where that
// cannot be told, says the counts were not made (CauseConfig).
func (r *repoRun) switched(a RepoAudit, was, head []*audit.Switches) {
	var shipped []*audit.Switches
	for _, f := range a.Shipped {
		shipped = append(shipped, audit.SwitchesOf(audit.Doc{Path: f.Path, Text: f.Text}, countings(a.Counting), a.TOML))
	}
	found, untold := audit.CheckSwitches(audit.RepoRules(a.Rules), was, head, shipped)
	r.Findings = append(r.Findings, found...)
	for _, why := range untold {
		r.cannot(audit.KeyCounts, model.CauseConfig, why)
	}
}

// headRuns is the switches of the counted takes. A linter config of left, the
// paths not read at the merge base, is on neither side, and a row says so: what
// it switches off cannot be told.
func (r *repoRun) headRuns(a RepoAudit, takes []take, left map[string]bool) []*audit.Switches {
	for _, p := range slices.Sorted(maps.Keys(left)) {
		if audit.SwitchesOf(audit.Doc{Path: p}, countings(a.Counting), a.TOML) != nil {
			r.gap(audit.KeyCounts, model.CauseConfig, p+" is a linter config that was not read at the merge base, so what it switches off cannot be told")
		}
	}
	var runs []*audit.Switches
	for _, t := range takes {
		if a.counted(t.Path) && !left[t.Path] {
			runs = append(runs, t.Switches)
		}
	}
	return runs
}
