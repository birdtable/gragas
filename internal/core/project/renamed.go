package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// CurrentIDs gives the id a rule of rules has now for an id it had before it
// was renumbered, and any other id as it is. A project's records are read by
// it, so that a row written under an old id holds.
func CurrentIDs(rules []model.Rule) func(string) string {
	now := map[string]string{}
	for _, r := range rules {
		for _, old := range r.Aliases {
			now[string(old)] = string(r.ID)
		}
	}
	return func(id string) string {
		if to, ok := now[id]; ok {
			return to
		}
		return id
	}
}

// RenamedChecks is rows with each rule under the id current gives it.
func RenamedChecks(rows []model.HeldCheck, current func(string) string) []model.HeldCheck {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Rule = current(out[i].Rule)
	}
	return out
}

// Renamed is the record with each rule under the id current gives it.
func (r WeakerRecord) Renamed(current func(string) string) WeakerRecord {
	r.Lines, r.Comments = slices.Clone(r.Lines), slices.Clone(r.Comments)
	for _, lines := range [][]WeakerLine{r.Lines, r.Comments} {
		for i := range lines {
			lines[i].Rule = current(lines[i].Rule)
		}
	}
	r.Findings = slices.Clone(r.Findings)
	for i := range r.Findings {
		r.Findings[i].Rule = current(r.Findings[i].Rule)
	}
	r.Findings = oneRowEach(r.Findings)
	r.Exits = movedExits(r.Exits, r.Stages, current)
	return r
}

// oneRowEach is rows with the rows of one tool, rule and file made one, at the
// larger count: two numbers of one rule may have counted the same findings, so
// their sum would let as many new ones in.
func oneRowEach(rows []model.BaselineRow) []model.BaselineRow {
	at := map[baselineKey]int{}
	out := rows[:0]
	for _, row := range rows {
		if i, ok := at[keyOf(row)]; ok {
			out[i].Count = max(out[i].Count, row.Count)
			continue
		}
		at[keyOf(row)] = len(out)
		out = append(out, row)
	}
	return out
}
