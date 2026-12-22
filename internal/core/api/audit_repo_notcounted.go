package coreapi

// The counted files a repository run cannot count, and the merge base's side
// of the counts.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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

// passedNamed is how many of the files a secret scanner passes over their row
// names.
const passedNamed = 3

// passedOver says in one row, with the first names, which files the counts
// read for no secret scanner's ignore comments: a repository may track
// hundreds of archives and fonts.
func (r *repoRun) passedOver(takes []take) {
	var paths []string
	for _, t := range takes {
		if t.Passed {
			paths = append(paths, t.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	slices.Sort(paths)
	named := strings.Join(paths[:min(len(paths), passedNamed)], ", ")
	if len(paths) > passedNamed {
		named += " and more"
	}
	r.part(audit.KeyCounts, fmt.Sprint(len(paths))+" files begin as ones a secret scanner does not read, so its ignore comments were not counted in them: "+named)
}

// baseCounts is the counted lines of each file of object at the merge base,
// and the paths it left out: one that could not be read or is past maxRead,
// each named in a row. ran is the switches of the files it read. holds is the paths whose work-tree text has a counted
// line a rule binds. ok is false where the run is over.
func (r *repoRun) baseCounts(ctx context.Context, a RepoAudit, base string, object map[string]string, holds map[string]bool) (was []audit.Counted, ran []*audit.Switches, left map[string]bool, ok bool) {
	count := audit.NewCounter(countings(a.Counting))
	left = map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(object)) {
		b, err := a.History.Blob(ctx, a.Root, base, p)
		switch {
		case ctx.Err() != nil:
			r.cannot(audit.KeyCounts, model.CauseHistory, "the files at the merge base could not be read: "+ctx.Err().Error())
			return nil, nil, nil, false
		case errors.Is(err, port.ErrPastCap), err == nil && len(b) > maxRead:
			left[p] = true
			why := p + " is too large to be read at the merge base and was not counted"
			if holds[p] {
				r.gap(audit.KeyCounts, model.CauseBaseCopy, why+", so the counted lines it holds now cannot be told from old ones")
			} else {
				r.part(audit.KeyCounts, why)
			}
		case err != nil:
			left[p] = true
			r.gap(audit.KeyCounts, model.CauseHistory, p+" could not be read at the merge base and was not counted: "+err.Error())
		default:
			doc := audit.Doc{Path: p, Text: string(b)}
			was = append(was, count(doc)...)
			ran = append(ran, audit.SwitchesOf(doc, countings(a.Counting), a.TOML))
		}
	}
	return was, ran, left, true
}
