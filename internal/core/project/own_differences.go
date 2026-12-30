package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// OwnDifferences are the lines of the project's own linter files by which it
// differs on a rule, by rule: one a file, with the word that says most of the
// file's lines and the first line that has it. mask hides what may not be said
// of a file's path.
func OwnDifferences(own []model.OwnEntry, mask func(string) string) map[model.RuleID][]model.RuleDifference {
	// The words of a line that gives a rule something else than the release
	// does, the one that says most last.
	rank := []model.OwnWord{model.OwnDiffers, model.OwnUnjudged, model.OwnWeaker}
	out := map[model.RuleID][]model.RuleDifference{}
	for _, e := range own {
		if !slices.Contains(rank, e.Word) {
			continue
		}
		id := model.RuleID(e.Key)
		d := model.RuleDifference{Kind: model.DiffOwnLine, Path: mask(e.File), Word: e.Word, Line: e.Line}
		i := slices.IndexFunc(out[id], func(was model.RuleDifference) bool { return was.Path == d.Path })
		switch {
		case i < 0:
			out[id] = append(out[id], d)
		case slices.Index(rank, d.Word) > slices.Index(rank, out[id][i].Word):
			out[id][i] = d
		}
	}
	return out
}
