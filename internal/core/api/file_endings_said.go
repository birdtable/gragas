package coreapi

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// sayEndings adds the row of the rules whose linters do not read every ending
// they name and the project tracks, and keeps in unlinted the linters of each
// rule they read none of. The row names no tool, so it ends no run: the project
// cannot mend it.
func (c *placedCheck) sayEndings() {
	gaps := gapsOf(c.in.book.Rules, c.ruled, c.reads, c.in.tracks)
	if c.in.listed != nil && namesEndings(c.in.book.Rules, c.ruled) && !c.in.listed() {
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
