package link_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// cleanCheckers is a rulebook at its repository's root, built on a base: a row
// for its own checker code, whose folder holds it, a row for the base's by
// reference, and a binding that names its own. Every finding below is one change
// of it.
func cleanCheckers() link.CheckerCode {
	return link.CheckerCode{
		Table:   "checkers.jsonl",
		Named:   []string{"own-plugin", "base-analyzer"},
		Listing: []string{"checkers/own-plugin/plugin.so", "checkers/own-plugin/testdata/case.txt"},
		Rows: []model.CheckerRecord{
			{Name: "own-plugin", Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"},
			{Name: "base-analyzer", Tool: "lint-a", Publisher: "sam", From: "base-go"},
		},
		Book: model.Book{
			Identity: model.RulebookIdentity{Name: "acme-go", Base: &model.Base{Name: "base-go", Version: "1.0.0"}},
			Rules:    []model.Rule{{ID: "acme.errors.1", Bindings: []model.Binding{{Tool: "lint-a", Key: "own", Checker: "own-plugin"}}}},
		},
	}
}

// putRow puts r in the table, in the place of the row of its name.
func putRow(in *link.CheckerCode, r model.CheckerRecord) {
	in.Rows = slices.DeleteFunc(in.Rows, func(have model.CheckerRecord) bool { return have.Name == r.Name })
	in.Rows = append(in.Rows, r)
	if !slices.Contains(in.Named, r.Name) {
		in.Named = append(in.Named, r.Name)
	}
}

// putOwn gives the rulebook checker code of its own by name: its row, and its
// code in its folder.
func putOwn(in *link.CheckerCode, name string) {
	putRow(in, model.CheckerRecord{Name: name, Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"})
	in.Listing = append(in.Listing, "checkers/"+name+"/plugin.so")
}

// takeOut takes every file at or below path out of the folder.
func takeOut(in *link.CheckerCode, path string) {
	in.Listing = slices.DeleteFunc(in.Listing, func(p string) bool { return p == path || strings.HasPrefix(p, path+"/") })
}

// bind has the rulebook's one rule name the checker code name.
func bind(in *link.CheckerCode, name string) { in.Book.Rules[0].Bindings[0].Checker = name }

// checkerPlants are the findings about checker code, each as one change of the
// clean rulebook and what its findings say.
func checkerPlants() map[string]struct {
	plant func(in *link.CheckerCode)
	says  []string
} {
	return map[string]struct {
		plant func(in *link.CheckerCode)
		says  []string
	}{
		"code no row lists": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/stray/stray.so", "checkers/stray/more.so")
		}, []string{"checker code in checkers/stray/ has no declaration, so a consumer's tools would load code the rulebook does not declare (fix: give it a row in checkers.jsonl by its name, tool, publisher and tests"}},
		"code with a row, in a rulebook a folder down": {func(in *link.CheckerCode) {
			in.Named = nil
		}, []string{"checker code in checkers/own-plugin/ stands in the rulebook's own folder, and its row in checkers.jsonl declares checkers/own-plugin/ at the repository's root (fix: move it to checkers/own-plugin/ at the repository's root"}},
		"code straight under checkers/": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/loose.so")
		}, []string{"stands straight under checkers/"}},
		"a repository's folder in an artifact": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/own-plugin/.git/HEAD", "checkers/own-plugin/.git/config")
		}, []string{"checkers/own-plugin/.git: a repository's own .git stands under checkers/"}},
		"a linked checkout's file below an artifact, in capitals": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/own-plugin/testdata/.GIT")
		}, []string{"checkers/own-plugin/testdata/.GIT: a repository's own .git stands under checkers/"}},
		"a .git straight under checkers/": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/.git/plugin.so")
		}, []string{"checkers/.git: a repository's own .git stands under checkers/"}},
		"a .git in the folder of a row by reference": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/base-analyzer/.git")
		}, []string{"checkers/base-analyzer/.git: a repository's own .git stands under checkers/"}},
		"a binding that names no row": {func(in *link.CheckerCode) {
			bind(in, "ghost-plugin")
		}, []string{"acme.errors.1's lint-a binding names the checker code ghost-plugin, which the rulebook does not declare"}},
		"a binding of another tool": {func(in *link.CheckerCode) {
			in.Book.Rules[0].Bindings[0].Tool = "lint-b"
		}, []string{"names the checker code own-plugin, which is declared for lint-a"}},
		"a row from a rulebook that is no base": {func(in *link.CheckerCode) {
			in.Book.Identity.Base = nil
		}, []string{"base-analyzer is declared from base-go, which is no base of this rulebook"}},
	}
}

// TestTheRowsOfATableDeclareTheCheckerCode (gates.plants.1): the clean control
// has no finding and a declaration for each row; each plant turns on its
// finding, and only it, and no advice names a file a rulebook doesn't have.
// Risk: checker code a consumer's tools load that no row lists, or a row that
// takes a check from a rulebook this one is not built on.
func TestTheRowsOfATableDeclareTheCheckerCode(t *testing.T) {
	t.Parallel()
	decls, found := link.Checkers(cleanCheckers())
	if len(found) != 0 {
		t.Fatalf("the clean control has findings: %+v", found)
	}
	want := []model.Checker{
		{Format: model.FormatVersion, Name: "own-plugin", Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"},
		{Format: model.FormatVersion, Name: "base-analyzer", Tool: "lint-a", Publisher: "sam", From: "base-go"},
	}
	if !slices.Equal(decls, want) {
		t.Fatalf("the rows declare %+v, want %+v", decls, want)
	}
	for name, c := range checkerPlants() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := cleanCheckers()
			c.plant(&in)
			_, found := link.Checkers(in)
			var said []string
			for _, f := range found {
				line := f.Entity + ": " + f.Msg + " (fix: " + f.Fix + ")"
				said = append(said, line)
				if strings.Contains(line, "checker.yaml") || strings.Contains(line, "rulebook.yaml") {
					t.Errorf("the finding names a file no rulebook has: %s", line)
				}
			}
			if len(said) != len(c.says) {
				t.Fatalf("got %d findings, want %d:\n%s", len(said), len(c.says), strings.Join(said, "\n"))
			}
			for _, w := range c.says {
				if !slices.ContainsFunc(said, func(line string) bool { return strings.Contains(line, w) }) {
					t.Errorf("no finding says %q:\n%s", w, strings.Join(said, "\n"))
				}
			}
		})
	}
}

// TestARowFromAComposedBaseIsNoFinding: a release over a base names the
// rulebooks a check is from in its bases, and a row from one of them stands.
// Risk: a base's own checker code refused in the release made over it.
func TestARowFromAComposedBaseIsNoFinding(t *testing.T) {
	t.Parallel()
	in := cleanCheckers()
	in.Book.Identity.Base = nil
	in.Book.Identity.Bases = []model.Base{{Name: "base-go", Version: "1.0.0"}}
	if _, found := link.Checkers(in); len(found) != 0 {
		t.Errorf("findings %+v", found)
	}
}

// fixes are the ways out of a finding, each followed on the planted rulebook.
type fixes = map[string]func(in *link.CheckerCode)

// closurePlants are the findings about checker code with every way out their
// fix lines give.
func closurePlants() map[string]struct {
	plant func(in *link.CheckerCode)
	ways  fixes
} {
	return map[string]struct {
		plant func(in *link.CheckerCode)
		ways  fixes
	}{
		"code no row lists": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/stray-plugin/stray.so") },
			fixes{"give it a row": func(in *link.CheckerCode) { putOwn(in, "stray-plugin") }}},
		"code with a row, in a rulebook a folder down": {
			func(in *link.CheckerCode) { in.Named = nil },
			fixes{"move it to the root": func(in *link.CheckerCode) { takeOut(in, "checkers/own-plugin") }}},
		"a .git in an artifact": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/own-plugin/.git/HEAD") },
			fixes{"take it out": func(in *link.CheckerCode) { takeOut(in, "checkers/own-plugin/.git") }}},
		"code straight under checkers/": {
			func(in *link.CheckerCode) { in.Listing = append(in.Listing, "checkers/loose.so") },
			fixes{"move it into a folder with a row": func(in *link.CheckerCode) {
				takeOut(in, "checkers/loose.so")
				putOwn(in, "loose-plugin")
			}}},
		"a row from a rulebook that is no base": {
			func(in *link.CheckerCode) { in.Book.Identity.Base = nil },
			fixes{"declare it as the rulebook's own": func(in *link.CheckerCode) { putOwn(in, "base-analyzer") }}},
		"a binding that names no row": {
			func(in *link.CheckerCode) { bind(in, "ghost-plugin") },
			fixes{
				"declare it":                 func(in *link.CheckerCode) { putOwn(in, "ghost-plugin") },
				"bind to a tool's own entry": func(in *link.CheckerCode) { bind(in, "") },
			}},
		"a binding of another tool": {
			func(in *link.CheckerCode) { in.Book.Rules[0].Bindings[0].Tool = "lint-b" },
			fixes{
				"bind it with the row's tool": func(in *link.CheckerCode) { in.Book.Rules[0].Bindings[0].Tool = "lint-a" },
				"name an artifact of its tool": func(in *link.CheckerCode) {
					putOwn(in, "b-plugin")
					putRow(in, model.CheckerRecord{Name: "b-plugin", Tool: "lint-b", Publisher: "alex"})
					bind(in, "b-plugin")
				},
			}},
	}
}

// TestEveryCheckerFindingsFixLeavesNoFinding: each finding, planted on
// the clean rulebook, is followed down every way out its fix line gives, each
// from the plant afresh, and each leaves no finding, so no fix sends the
// author to another.
// Risk: a finding whose fix is another finding, which an author can never
// clear.
func TestEveryCheckerFindingsFixLeavesNoFinding(t *testing.T) {
	t.Parallel()
	for name, c := range closurePlants() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			planted := cleanCheckers()
			c.plant(&planted)
			_, found := link.Checkers(planted)
			if len(found) == 0 {
				t.Fatal("the plant gives no finding")
			}
			for _, f := range found {
				if ways := strings.Count(f.Fix, ", or ") + 1; len(found) == 1 && ways > len(c.ways) {
					t.Errorf("the fix %q gives %d ways out, and the test follows %d", f.Fix, ways, len(c.ways))
				}
			}
			for way, fix := range c.ways {
				in := cleanCheckers()
				c.plant(&in)
				fix(&in)
				if _, found := link.Checkers(in); len(found) != 0 {
					t.Errorf("%s: after the fix, findings remain: %+v", way, found)
				}
			}
		})
	}
}
