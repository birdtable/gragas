package coreapi

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// mostGlobs caps what the sets of one glob are written out to.
const mostGlobs = 64

// endingsOf are the endings of the files glob names, as .ts, each of a set of
// them ({ts,tsx}, [jt]s), none where it names none. read is false where the
// glob's ending is written in a form that is not read here.
func endingsOf(glob string) (endings []string, read bool) {
	globs, read := withoutSets(glob)
	for _, one := range globs {
		ending := strings.ToLower(path.Ext(path.Base(one)))
		switch {
		case ending == ".*": // every file, and so no ending
		case strings.ContainsAny(ending, "*?{}"):
			return nil, false
		case strings.ContainsAny(ending, "[]"):
			each, ok := eachOfClass(ending)
			if !ok {
				return nil, false
			}
			endings = append(endings, each...)
		case ending != "":
			endings = append(endings, ending)
		}
	}
	slices.Sort(endings)
	return slices.Compact(endings), read
}

// withoutSets is glob written out once for each word of its sets in braces,
// not read where a brace stands alone or the globs are too many.
func withoutSets(glob string) (globs []string, read bool) {
	left := []string{glob}
	for len(left) > 0 {
		one := left[0]
		left = left[1:]
		end := strings.IndexByte(one, '}')
		start := -1
		if end >= 0 {
			start = strings.LastIndexByte(one[:end], '{')
		}
		switch {
		case end < 0 && !strings.Contains(one, "{"):
			globs = append(globs, one)
		case start < 0:
			return nil, false
		default:
			for word := range strings.SplitSeq(one[start+1:end], ",") {
				left = append(left, one[:start]+word+one[end+1:])
			}
		}
		if len(left)+len(globs) > mostGlobs {
			return nil, false
		}
	}
	return globs, true
}

// eachOfClass is ending once for each letter of its one class, as .[jt]s, not
// read for a class that is negated or a range, or a second one.
func eachOfClass(ending string) (endings []string, read bool) {
	before, rest, _ := strings.Cut(ending, "[")
	class, after, closed := strings.Cut(rest, "]")
	if !closed || class == "" || strings.ContainsAny(class, "!^-\\") || strings.ContainsAny(after, "[]") {
		return nil, false
	}
	for _, letter := range class {
		endings = append(endings, before+string(letter)+after)
	}
	return endings, true
}

// trackedEndings says whether the repository at root tracks a file of ending,
// staged ones included: an untracked file would give one machine another
// config than CI has. listed is false where the tracked files can't be listed,
// and has then says no of every ending. The files are listed at the first ask.
func trackedEndings(ctx context.Context, root model.Root, open func() (port.History, error)) (has func(string) bool, listed func() bool) {
	list := sync.OnceValue(func() audit.TrackedFiles { return trackedFiles(ctx, root, open) })
	has = func(ending string) bool {
		return slices.ContainsFunc(list().Paths, func(at string) bool { return strings.HasSuffix(strings.ToLower(at), ending) })
	}
	return has, func() bool { return list().Known }
}

// namesEndings says whether a rule asked of a linter names an ending.
func namesEndings(rules []model.Rule, ruled map[string]map[string][]string) bool {
	linting := lintersByRule(ruled)
	return slices.ContainsFunc(rules, func(r model.Rule) bool {
		return linting[string(r.ID)] != nil && len(endingsAbout(r)) > 0
	})
}

// unlistedSaid is what a build and check say where the tracked files can't be
// listed.
const unlistedSaid = "the tracked files could not be listed, so it isn't known which file endings the rules miss"

// namedEndings is packages with each entry that has no files of its own
// covering, beside every file, those of the endings m's tool reads only where
// named: those a rule of the entry names and has says there are files of.
func namedEndings(m plugin.Tool, rules []model.Rule, has func(string) bool, packages []plugin.BuildPackage) []plugin.BuildPackage {
	if has == nil || m.FileEndings == nil || len(m.FileEndings.WhereNamed) == 0 {
		return packages
	}
	about := make(map[string][]string, len(rules))
	for _, r := range rules {
		about[string(r.ID)] = endingsAbout(r)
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
	// unformed are, by rule asked of a linter, its globs whose ending is
	// written in a form that is not read.
	unformed map[model.RuleID][]string
}

// gapsOf is the gaps of rules in a project that has says which endings it
// tracks. ruled are, by tool and package folder, the rules its build was asked
// for, and reads what each such tool's plugin says its tool reads, nil where it
// says nothing: a rule's linters are the tools asked for it.
func gapsOf(rules []model.Rule, ruled map[string]map[string][]string, reads map[string]*plugin.FileEndings, has func(string) bool) endingGaps {
	out := endingGaps{unread: map[model.RuleID][]string{}, unknown: map[string][]string{}, held: map[model.RuleID][]string{}, unformed: map[model.RuleID][]string{}}
	if has == nil {
		return out
	}
	linting := lintersByRule(ruled)
	for _, r := range rules {
		linters := linting[string(r.ID)]
		if len(linters) == 0 {
			continue
		}
		for _, glob := range r.Files {
			if _, read := endingsOf(glob); !read {
				out.unformed[r.ID] = append(out.unformed[r.ID], glob)
			}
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
	if in.listed != nil && !in.listed() && namesEndings(in.book.Rules, to.ruled) {
		note(func(func(string) string) string { return unlistedSaid })
	}
	for _, rule := range slices.Sorted(maps.Keys(gaps.unformed)) {
		note(func(say func(string) string) string { return unformedSaid(rule, gaps.unformed[rule], say) })
	}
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
	if c.in.listed != nil && !c.in.listed() && namesEndings(c.in.book.Rules, c.ruled) {
		c.unchecked(unlistedSaid)
	}
	for _, rule := range slices.Sorted(maps.Keys(gaps.unformed)) {
		c.unchecked(unformedSaid(rule, gaps.unformed[rule], c.say))
	}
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

// unformedSaid is what a build and check say of the globs of rule whose ending
// is not read.
func unformedSaid(rule model.RuleID, globs []string, say func(string) string) string {
	return fmt.Sprintf("it isn't known which file endings %s names by %s", say(string(rule)), say(strings.Join(globs, " and ")))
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
		endings, _ := endingsOf(glob)
		out = append(out, endings...)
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
	return r.Scope == nil || len(r.Scope.Paths) == 0 || slices.ContainsFunc(r.Scope.Paths, func(glob string) bool {
		endings, _ := endingsOf(glob)
		return slices.Contains(endings, ending)
	})
}
