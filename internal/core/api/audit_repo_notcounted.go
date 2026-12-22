package coreapi

// The counted files a repository run cannot count, and the merge base's side
// of the counts.

import (
	"bytes"
	"context"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// leaveOut takes each counted file of lost out of object and names it in a
// row, which ends the run not ready unless git's id says the file is as at the
// merge base.
func (r *repoRun) leaveOut(ctx context.Context, a RepoAudit, lost, object map[string]string) {
	for _, p := range slices.Sorted(maps.Keys(lost)) {
		if !a.counted(p) {
			continue
		}
		why := p + " " + lost[p] + " and was not counted"
		if id := object[p]; id != "" && slices.Equal(workObjects(ctx, a, []take{{Path: p}}), []string{id}) {
			r.part(audit.KeyCounts, why)
		} else {
			r.gap(audit.KeyCounts, model.CauseFile, why)
		}
		delete(object, p)
	}
}

// baseCounts is the counted lines of each file of object at the merge base,
// and the paths it left out: one that could not be read or is past maxRead,
// each named in a row. holds is the paths whose work-tree text has a counted
// line a rule binds. ok is false where the run is over.
func (r *repoRun) baseCounts(ctx context.Context, a RepoAudit, base string, object map[string]string, holds map[string]bool) (was []audit.Counted, left map[string]bool, ok bool) {
	count := audit.NewCounter(countings(a.Counting))
	left = map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(object)) {
		b, err := a.History.Blob(ctx, a.Root, base, p)
		switch {
		case ctx.Err() != nil:
			r.cannot(audit.KeyCounts, model.CauseHistory, "the files at the merge base could not be read: "+ctx.Err().Error())
			return nil, nil, false
		case err != nil:
			left[p] = true
			r.gap(audit.KeyCounts, model.CauseHistory, p+" could not be read at the merge base and was not counted: "+err.Error())
		case len(b) > maxRead && a.formsAlone(p):
			found, err := audit.CountForms(countings(a.Counting), p, bytes.NewReader(b))
			if err != nil {
				left[p] = true
				r.gap(audit.KeyCounts, model.CauseHistory, p+" could not be read at the merge base and was not counted: "+err.Error())
				continue
			}
			was = append(was, found...)
		case len(b) > maxRead:
			left[p] = true
			why := p + " " + pastCap() + " at the merge base and was not counted"
			if holds[p] {
				r.gap(audit.KeyCounts, model.CauseBaseCopy, why+", so the counted lines it holds now cannot be told from old ones")
			} else {
				r.part(audit.KeyCounts, why)
			}
		default:
			was = append(was, count(audit.Doc{Path: p, Text: string(b)})...)
		}
	}
	return was, left, true
}
