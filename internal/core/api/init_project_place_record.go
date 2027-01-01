package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// withRecord is targets and pl with the write of the record of weaker lines in
// front, and why there is none where it cannot be written, untold among the
// reasons.
func (w weakerLines) withRecord(untold []project.Said, targets []model.Target, pl model.Plan) ([]model.Target, model.Plan) {
	if len(untold) > 0 {
		pl.Sections = slices.Concat(pl.Sections, w.saidSection(unwrittenTitle, untold))
		return targets, pl
	}
	t, c, read, ok, unmade := w.seen.weakerRecordWrite(w.own.tree, w.own.root, "", w.own.say)
	pl.Sections = slices.Concat(pl.Sections, unmade)
	if ok {
		targets = slices.Insert(targets, 0, t)
		pl.Delta.Changes, pl.Inputs = append(pl.Delta.Changes, c), append(pl.Inputs, read)
	}
	return targets, pl
}

// seeFromTop has seen name the recorded files from the repository's root, and
// answers why the record cannot be written where that cannot be told.
func (o ownSettings) seeFromTop(seen *weakerSeen) []project.Said {
	below, err := o.above()
	if err == nil && below != "" {
		seen.below = below
		seen.top, err = o.tree.Locate(string(o.root), ".git")
	}
	if err == nil {
		return nil
	}
	return []project.Said{func(say func(string) string) string { return saidSentence(err.Error(), say) }}
}
