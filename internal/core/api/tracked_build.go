package coreapi

import (
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/generate"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// rulesTracking says whether the repository tracks the book's rules.json, read
// through the History port. An error is "cannot say": no git (the port then
// answers port.ErrUnavailable) or a history whose files could not be read.
func rulesTracking(ctx context.Context, p port.Ports, root model.Root, dir string) (bool, error) {
	files, err := p.History.Files(ctx, root, "")
	if err != nil {
		return false, err
	}
	rules := path.Join(dir, generate.RulesJSON)
	return slices.ContainsFunc(files, func(e model.Entry) bool { return e.Path == rules && !e.Dir }), nil
}

// rulesJSONIsBuildOutput is true when committed_generated calls rules.json a
// build output and the history says the repository does not track it. It fails
// closed: with a history that cannot be read (no git included), rules.json counts as
// committed and gen --check holds it to the sources.
func rulesJSONIsBuildOutput(ctx context.Context, p port.Ports, root model.Root, dir string, listed []string) bool {
	if len(listed) == 0 || slices.Contains(listed, generate.RulesJSON) {
		return false
	}
	tracked, err := rulesTracking(ctx, p, root, dir)
	return err == nil && !tracked
}

// trackedBuildFindings is the finding at load of a committed_generated that
// calls rules.json a build output while the repository tracks it: gen --check
// holds only the files the list names, so the list would switch off the check
// of a file that lands as committed. A history that cannot be read is a
// notice, and rules.json is then held as committed (rulesJSONIsBuildOutput).
func trackedBuildFindings(ctx context.Context, p port.Ports, root model.Root, l format.Loaded) (found, notices []format.Finding) {
	listed := l.Book.Identity.CommittedGenerated
	if len(listed) == 0 || slices.Contains(listed, generate.RulesJSON) {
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
	rules := path.Join(l.Dir, generate.RulesJSON)
	return []format.Finding{{File: file, Line: l.CommittedAt,
		Msg: "committed_generated calls " + generate.RulesJSON + " a build output, but the repository tracks " + rules + ", and gen --check would not hold it to the sources",
		Fix: "add " + generate.RulesJSON + " to committed_generated, or stop tracking " + rules}}, nil
}
