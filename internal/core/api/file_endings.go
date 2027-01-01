package coreapi

import (
	"context"
	"fmt"
	"maps"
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

// endingGaps are the rules a rulebook says more of than its linters read, by
// the endings of their files.
type endingGaps struct {
	// unread is, by rule, the endings that none of the rule's linters reads,
	// each of which says what it reads.
	unread map[model.RuleID][]string
	// unknown is, by linter that does not say what it reads, the endings of a
	// rule of its that no other linter of the rule lists.
	unknown map[string][]string
	// held is, by rule of unread, the endings one of its linters does read.
	held map[model.RuleID][]string
}

// gapsOf is the gaps of rules in a project that has says which endings it
// tracks. ruled are, by tool and package folder, the rules its build was asked
// for, and reads what each such tool's plugin says its tool reads, nil where it
// says nothing: a rule's linters are the tools asked for it.
func gapsOf(rules []model.Rule, ruled map[string]map[string][]string, reads map[string]*plugin.FileEndings, has func(string) bool) endingGaps {
	out := endingGaps{unread: map[model.RuleID][]string{}, unknown: map[string][]string{}, held: map[model.RuleID][]string{}}
	if has == nil {
		return out
	}
	linting := lintersByRule(ruled)
	for _, r := range rules {
		linters := linting[string(r.ID)]
		if len(linters) == 0 {
			continue
		}
		var held []string
		for _, ending := range endingsAbout(r) {
			switch {
			case !has(ending):
			case slices.ContainsFunc(linters, func(tool string) bool { return lists(reads[tool], r, ending) }):
				held = append(held, ending)
			default:
				out.add(r.ID, ending, linters, reads)
			}
		}
		if out.unread[r.ID] != nil {
			out.held[r.ID] = held
		}
	}
	return out
}

// add keeps the gap of rule in the files of ending, which none of linters lists.
func (g endingGaps) add(rule model.RuleID, ending string, linters []string, reads map[string]*plugin.FileEndings) {
	silent := slices.DeleteFunc(slices.Clone(linters), func(tool string) bool { return reads[tool] != nil })
	if len(silent) == 0 {
		g.unread[rule] = append(g.unread[rule], ending)
		return
	}
	for _, tool := range silent {
		if !slices.Contains(g.unknown[tool], ending) {
			g.unknown[tool] = append(g.unknown[tool], ending)
			slices.Sort(g.unknown[tool])
		}
	}
}

// lintersByRule is ruled turned round: by rule, the tools asked for it in any
// folder, sorted.
func lintersByRule(ruled map[string]map[string][]string) map[string][]string {
	out := map[string][]string{}
	for _, tool := range slices.Sorted(maps.Keys(ruled)) {
		for _, rules := range ruled[tool] {
			for _, id := range rules {
				if !slices.Contains(out[id], tool) {
					out[id] = append(out[id], tool)
				}
			}
		}
	}
	return out
}

// noteEndings adds to to's notes what its builds leave unread by the endings of
// a rule's files, once every tool is built: a line for each rule none of whose
// linters reads an ending the project tracks, and one for each linter that does
// not say what it reads.
func (o ownSettings) noteEndings(in projectBooked, to *toPlace) {
	gaps := gapsOf(in.book.Rules, to.ruled, to.reads, in.tracks)
	note := func(said func(say func(string) string) string) {
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	linting := lintersByRule(to.ruled)
	for _, rule := range slices.Sorted(maps.Keys(gaps.unread)) {
		note(func(say func(string) string) string {
			return fmt.Sprintf("%s is not done in %s files: %s can't read them",
				say(string(rule)), strings.Join(gaps.unread[rule], ", "), saidTools(linting[string(rule)], say))
		})
	}
	for _, tool := range slices.Sorted(maps.Keys(gaps.unknown)) {
		note(func(say func(string) string) string {
			return fmt.Sprintf("it isn't known whether %s reads %s files, which a rule of its names: its plugin doesn't say which it reads",
				say(tool), strings.Join(gaps.unknown[tool], ", "))
		})
	}
}

// sayEndings adds the row of the rules whose linters do not read every ending
// they name and the project tracks, and keeps in unlinted the linters of each
// rule they read none of. The row names no tool, so it ends no run: the project
// cannot mend it.
func (c *placedCheck) sayEndings() {
	gaps := gapsOf(c.in.book.Rules, c.ruled, c.reads, c.in.tracks)
	if len(gaps.unread) == 0 {
		return
	}
	linting := lintersByRule(c.ruled)
	var said []string
	for _, rule := range slices.Sorted(maps.Keys(gaps.unread)) {
		held := strings.Join(gaps.held[rule], ", ")
		if held == "" {
			held = "no file"
			if c.unlinted != nil {
				c.unlinted[rule] = linting[string(rule)]
			}
		}
		said = append(said, fmt.Sprintf("%s is held in %s, not in %s", c.say(string(rule)), held, strings.Join(gaps.unread[rule], ", ")))
	}
	c.unchecked(fmt.Sprintf("rules not held in every file they name, since their linters can't read them all (%d): %s", len(said), strings.Join(said, "; ")))
}

// saidTools is tools as a line says them.
func saidTools(tools []string, say func(string) string) string {
	out := make([]string, len(tools))
	for i, tool := range tools {
		out[i] = say(tool)
	}
	return strings.Join(out, " and ")
}

// endingsAbout is the endings of the files r is about, each once, sorted.
func endingsAbout(r model.Rule) []string {
	var out []string
	for _, glob := range r.Files {
		if ending := endingOf(glob); ending != "" {
			out = append(out, ending)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// lists says whether a tool that reads e holds r in the files of ending.
func lists(e *plugin.FileEndings, r model.Rule, ending string) bool {
	switch {
	case e == nil:
		return false
	case slices.Contains(e.ByDefault, ending):
		return true
	case !slices.Contains(e.WhereNamed, ending):
		return false
	}
	return r.Scope == nil || len(r.Scope.Paths) == 0 || slices.ContainsFunc(r.Scope.Paths, func(glob string) bool { return endingOf(glob) == ending })
}
