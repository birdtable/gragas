package porttest

import (
	"context"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// WorkPaths answers the seeded index, its links, and the untracked files of
// the seeded HEAD.
func (x historyPort) WorkPaths(_ context.Context, root model.Root) ([]string, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	r, err := x.w.repoOf("History.WorkPaths", root)
	if err != nil {
		return nil, err
	}
	out := slices.Collect(maps.Keys(r.Index))
	out = slices.AppendSeq(out, maps.Keys(r.IndexLinks))
	if r.Head != nil {
		out = append(out, r.Head.Untracked...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
