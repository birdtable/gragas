package coreapi

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// toJudge is what a manifest's wiring.judges is held against: the
// tracked and untracked files that git does not ignore, by their paths from
// the project's root and, where the project is a folder of a repository, from
// the repository's root too. listed is false where they could not be listed,
// and every file is then taken to be there.
type toJudge struct {
	paths  []string
	listed bool
}

// judgedAt lists the files of the project at root.
func judgedAt(ctx context.Context, p *port.Ports, root model.Root) toJudge {
	lister, ok := p.History.(interface {
		WorkPaths(context.Context, model.Root) ([]string, error)
	})
	if !ok {
		return toJudge{}
	}
	paths, err := lister.WorkPaths(ctx, root)
	if err != nil {
		return toJudge{}
	}
	top, err := p.Tree.Locate(string(root), ".git")
	if err != nil {
		return toJudge{}
	}
	if top != root {
		above, err := lister.WorkPaths(ctx, top)
		if err != nil {
			return toJudge{}
		}
		paths = append(paths, above...)
	}
	return toJudge{paths: paths, listed: true}
}

// nothing is why m's tool has nothing to judge here, "" where it has, where
// its manifest does not say what it judges, and where nothing was listed.
func (j toJudge) nothing(m modelplugin.Tool) string {
	if !j.listed || m.Wiring == nil || len(m.Wiring.Judges) == 0 {
		return ""
	}
	for _, glob := range m.Wiring.Judges {
		if slices.ContainsFunc(j.paths, func(at string) bool { return project.PathGlob(glob, at) }) {
			return ""
		}
	}
	return "it has nothing to judge here: no tracked or untracked file matches " + modelplugin.Shown(strings.Join(m.Wiring.Judges, ", "))
}

// sayNothing adds to out, once, the line that no hook line and no CI step is
// asked for tool, and why.
func sayNothing(out *model.ProjectCheck, tool, why string) {
	msg := "no hook line and no CI step is asked for " + tool + ": " + why
	if !slices.ContainsFunc(out.NotChecked, func(n model.NotChecked) bool { return n.Msg == msg }) {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Tool: tool, Msg: msg})
	}
}

// nothingHere says of each tool with nothing to judge that no line is asked
// for it. unknown are its must rules that no waiver clears, which nothing
// runs and so none counts as held.
func (c ciTools) nothingHere(ctx context.Context, in wiredProject, mask func(string) string, out model.ProjectCheck) (_ model.ProjectCheck, unknown []model.RuleID) {
	for _, tool := range slices.Sorted(maps.Keys(c.manifests)) {
		why := c.judged.nothing(c.manifests[tool])
		if why == "" {
			continue
		}
		sayNothing(&out, mask(tool), mask(why))
		must := mustHeldBy(c.book, c.inPlay, []string{tool}, noRow)
		unknown = append(unknown, c.unwaived(ctx, in, "", must)...)
	}
	return out, unknown
}
