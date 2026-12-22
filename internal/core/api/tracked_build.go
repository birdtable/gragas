package coreapi

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// rulesJSON is the generated file a rulebook may keep out of its tree.
const rulesJSON = "rules.json"

// indexFiles is the files of the index, its links too: the submodules its
// listing marks are no files.
func indexFiles(ctx context.Context, h port.History, root model.Root) ([]model.Entry, error) {
	entries, err := h.Files(ctx, root, "")
	return slices.DeleteFunc(entries, func(e model.Entry) bool { return e.Submodule }), err
}

// rulesTracking says whether the repository tracks the book's rules.json, read
// through the History port. An error is "cannot say": no git (the port then
// answers port.ErrUnavailable) or a history whose files could not be read.
func rulesTracking(ctx context.Context, p port.Ports, root model.Root, dir string) (bool, error) {
	files, err := indexFiles(ctx, p.History, root)
	if err != nil {
		return false, err
	}
	rules := path.Join(dir, rulesJSON)
	return slices.ContainsFunc(files, func(e model.Entry) bool { return e.Path == rules && !e.Dir }), nil
}

// trackedBuildFindings is the finding at load of a committed_generated that
// calls rules.json a build output while the repository tracks it: the list
// names the files the repository commits, so a tracked file it leaves out is
// called a build output while it lands as committed. A history that cannot be read is a
// notice, and rules.json is then held as committed.
func trackedBuildFindings(ctx context.Context, p port.Ports, root model.Root, l format.Loaded) (found, notices []format.Finding) {
	listed := l.Book.Identity.CommittedGenerated
	if len(listed) == 0 || slices.Contains(listed, rulesJSON) {
		return nil, nil
	}
	file := below(l.Dir, format.IdentityFile)
	tracked, err := rulesTracking(ctx, p, root, l.Dir)
	switch {
	case err != nil:
		return nil, []format.Finding{{File: file, Line: l.CommittedAt,
			Msg: "committed_generated was not weighed against the tracked files, so rules.json is held as committed: " + err.Error()}}
	case !tracked:
		return nil, nil
	}
	rules := path.Join(l.Dir, rulesJSON)
	return []format.Finding{{File: file, Line: l.CommittedAt,
		Msg: "committed_generated calls " + rulesJSON + " a build output, but the repository tracks " + rules + ", which the list calls a build output",
		Fix: "add " + rulesJSON + " to committed_generated, or stop tracking " + rules}}, nil
}
