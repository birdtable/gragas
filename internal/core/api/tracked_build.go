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

// trackedBuildFindings is the finding at load of a committed_generated that
// calls rules.json a build output while the repository tracks it: gen --check
// holds only the files the list names, so the list would switch off the check
// of a file that lands as committed. Tracking is read through the History
// port; with no history to read (no git), rules.json counts as committed, and
// a history that cannot be read is a notice, not a finding.
func trackedBuildFindings(ctx context.Context, p port.Ports, root model.Root, l format.Loaded) (found, notices []format.Finding) {
	listed := l.Book.Identity.CommittedGenerated
	if len(listed) == 0 || slices.Contains(listed, generate.RulesJSON) || p.History == nil {
		return nil, nil
	}
	file := below(l.Dir, format.IdentityFile)
	files, err := p.History.Files(ctx, root, "")
	if err != nil {
		return nil, []format.Finding{{File: file, Line: l.CommittedAt,
			Msg: "committed_generated was not weighed against the tracked files: " + err.Error()}}
	}
	rules := path.Join(l.Dir, generate.RulesJSON)
	if !slices.ContainsFunc(files, func(e model.Entry) bool { return e.Path == rules && !e.Dir }) {
		return nil, nil
	}
	return []format.Finding{{File: file, Line: l.CommittedAt,
		Msg: "committed_generated calls " + generate.RulesJSON + " a build output, but the repository tracks " + rules + ", and gen --check would not hold it to the sources",
		Fix: "add " + generate.RulesJSON + " to committed_generated, or stop tracking " + rules}}, nil
}
