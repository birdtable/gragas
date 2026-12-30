package coreapi

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// toJudge is what a manifest's wiring.judges is held against: the
// tracked and untracked files that git does not ignore, by their paths from
// the project's root and, where the project is a folder of a repository, from
// the repository's root too. list answers them at the first manifest that
// judges, and no more than once. Where it is nil or says false they could not
// be listed, and every file is then taken to be there.
type toJudge struct {
	list func() ([]string, bool)
}

// judgedAt is the files of the project at root. A command's world holds no
// history, so they are listed by the one open opens, as at the first use.
func judgedAt(ctx context.Context, tree port.Tree, root model.Root, open func() (port.History, error)) toJudge {
	return toJudge{list: sync.OnceValues(func() ([]string, bool) { return workPaths(ctx, tree, root, open) })}
}

func workPaths(ctx context.Context, tree port.Tree, root model.Root, open func() (port.History, error)) ([]string, bool) {
	history, err := historyOf(open)
	if err != nil {
		return nil, false
	}
	lister, ok := history.(interface {
		WorkPaths(context.Context, model.Root) ([]string, error)
	})
	if !ok {
		return nil, false
	}
	paths, err := lister.WorkPaths(ctx, root)
	if err != nil {
		return nil, false
	}
	top, err := tree.Locate(string(root), ".git")
	if err != nil {
		return nil, false
	}
	if top != root {
		above, err := lister.WorkPaths(ctx, top)
		if err != nil {
			return nil, false
		}
		paths = append(paths, above...)
	}
	return paths, true
}

// below is the files of j for the project in folder of the root j lists: by
// their paths from folder too.
func (j toJudge) below(folder string) toJudge {
	if j.list == nil || !belowRoot(folder) {
		return j
	}
	return toJudge{list: func() ([]string, bool) {
		paths, listed := j.list()
		out := slices.Clone(paths)
		for _, at := range paths {
			if rest, ok := strings.CutPrefix(at, folder+"/"); ok {
				out = append(out, rest)
			}
		}
		return out, listed
	}}
}

// nothing is why m's tool has nothing to judge here, "" where it has, where
// its manifest does not say what it judges, and where nothing was listed.
func (j toJudge) nothing(m modelplugin.Tool) string {
	if j.list == nil || m.Wiring == nil || len(m.Wiring.Judges) == 0 {
		return ""
	}
	paths, listed := j.list()
	if !listed {
		return ""
	}
	for _, glob := range m.Wiring.Judges {
		if slices.ContainsFunc(paths, func(at string) bool { return project.PathGlob(glob, at) }) {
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
// runs and so none counts as held, also with no CI file to hold a step: a rule
// of a tool with nothing to judge is never held.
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
