package coreapi

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// endingOf is the ending of the files glob names, as .ts, "" where it names
// none.
func endingOf(glob string) string {
	ending := strings.ToLower(path.Ext(path.Base(glob)))
	if strings.ContainsAny(ending, "*?") {
		return ""
	}
	return ending
}

// trackedEndings says whether the repository at root tracks a file of ending,
// staged ones included: an untracked file would give one machine another
// config than CI has. The files are listed at the first ask.
func trackedEndings(ctx context.Context, root model.Root, open func() (port.History, error)) func(string) bool {
	list := sync.OnceValue(func() []string { return trackedFiles(ctx, root, open).Paths })
	return func(ending string) bool {
		return slices.ContainsFunc(list(), func(at string) bool { return strings.HasSuffix(at, ending) })
	}
}

// namedEndings is packages with each entry that has no files of its own
// covering, beside every file, those of the endings m's tool reads only where
// named: those a rule of the entry names and has says there are files of.
func namedEndings(m plugin.Tool, rules []model.Rule, has func(string) bool, packages []plugin.BuildPackage) []plugin.BuildPackage {
	if has == nil || m.FileEndings == nil || len(m.FileEndings.WhereNamed) == 0 {
		return packages
	}
	about := make(map[string][]string, len(rules))
	for _, r := range rules {
		for _, glob := range r.Files {
			about[string(r.ID)] = append(about[string(r.ID)], endingOf(glob))
		}
	}
	out := slices.Clone(packages)
	for i := range out {
		out[i].Entries = slices.Clone(out[i].Entries)
		for j, e := range out[i].Entries {
			if len(e.Files) > 0 {
				continue
			}
			if more := endingsNamed(m.FileEndings.WhereNamed, e.Rules, about, has); len(more) > 0 {
				out[i].Entries[j].Files = append([]string{"**"}, more...)
			}
		}
	}
	return out
}

// endingsNamed is the globs of the endings of only that a rule of rules is
// about and that has says there are files of, sorted.
func endingsNamed(only, rules []string, about map[string][]string, has func(string) bool) []string {
	var out []string
	for _, ending := range only {
		if slices.ContainsFunc(rules, func(id string) bool { return slices.Contains(about[id], ending) }) && has(ending) {
			out = append(out, "**/*"+ending)
		}
	}
	slices.Sort(out)
	return out
}
