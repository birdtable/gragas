package main

import (
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestALaterBooksMatcherStaysWithItsOwnRules: two rulebooks hold the tag gen
// and give it to other files. A rule each exempts by it holds over
// the files its own rulebook says. Planted failure: the two are one tag, with
// the matchers of both.
func TestALaterBooksMatcherStaysWithItsOwnRules(t *testing.T) {
	t.Parallel()
	const (
		made  = `{"matcher_kind":"path","name":null,"pattern":"**/*.gen.go","tag_id":"gen"}` + "\n"
		wide  = `{"matcher_kind":"path","name":null,"pattern":"**/*.go","tag_id":"gen"}` + "\n"
		byDep = `{"matcher_kind":"dependency","name":"example.com/gen","pattern":null,"tag_id":"gen"}` + "\n"
	)
	exempt := `"strength":"must","exemptions":[{"scope":"gen-files","reason":"a tool made it"}]`
	for name, c := range map[string]struct {
		matchers [2]string
		// at is the rulebook whose rule is exempt in, or scoped out of, gen
		at       int
		from, to string
	}{
		"both give it alike":            {[2]string{made, made}, 0, `"strength":"must"`, exempt},
		"the second gives more":         {[2]string{made, made + wide}, 0, `"strength":"must"`, exempt},
		"the first gives more":          {[2]string{made + wide, made}, 1, `"strength":"must"`, exempt},
		"one by path, one by a package": {[2]string{made, byDep}, 0, `"strength":"must"`, exempt},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			froms := [2]string{fixtureRelease(t), fixtureRelease(t)}
			for i, from := range froms {
				release := filepath.Join(from, "1.0.0")
				add := func(file, row string) { writeIn(t, release, file, readIn(t, release, file)+row) }
				add("tags.jsonl", `{"description":"A made file","dimension_id":"language","name":null,"position":2,"tag_id":"gen"}`+"\n")
				add("scopes.jsonl", `{"description":"made files","scope_id":"gen-files"}`+"\n")
				add("scope_tags.jsonl", `{"is_excluded":false,"scope_id":"gen-files","tag_id":"gen"}`+"\n")
				add("tag_matchers.jsonl", c.matchers[i])
				if i == c.at {
					edit(t, release, "code/go/rules/errors.jsonl", c.from, c.to)
				}
				if i == 1 {
					edit(t, release, "rulebook.json", `"name": "example"`, `"name": "second"`)
					edit(t, release, "code/go/rules/errors.jsonl", "handled or passed on", "never dropped")
				}
			}
			cfg, dir := projectOfReleases(t, froms[:], []string{"example", "second"})
			code, said := ranOver(t.Context(), t, cfg, dir, hoststore.New(storeFiles(), nil, coreapi.StoreFill()...), "query", "agent-rules", "--json")
			for _, want := range []string{"handled or passed on", "never dropped"} {
				if code != 0 || !strings.Contains(said, want) {
					t.Errorf("agent-rules: exit %d, no %q in\n%s", code, want, said)
				}
			}
		})
	}
}

// TestATagWhoseIDHoldsAColonIsDeclared: with one rulebook a tag whose own id has
// a colon is declared by its dimension and that whole id, and the package has
// its row. Risk: the id is cut at the colon as a later rulebook's name is, and
// the declaration gives the package no tag, with nothing said.
func TestATagWhoseIDHoldsAColonIsDeclared(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		declare string
		rows    bool
	}{"declared": {"language:language:odd", true}, "control: not declared": {"", false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			from := fixtureRelease(t)
			release := filepath.Join(from, "1.0.0")
			writeIn(t, release, "tags.jsonl", readIn(t, release, "tags.jsonl")+`{"description":"A dialect","dimension_id":"language","name":null,"position":2,"tag_id":"language:odd"}`+"\n")
			cfg, dir := projectOfReleases(t, []string{from}, []string{"example"})
			if c.declare != "" {
				declareTag(t, dir, c.declare)
			}
			code, out := said(t, cfg, dir, "query", "SELECT tag_id FROM package_tags", "--json")
			if code != 0 || strings.Contains(out, `"language:odd"`) != c.rows {
				t.Errorf("query: exit %d, a row of the tag: want %v:\n%s", code, c.rows, out)
			}
		})
	}
}
