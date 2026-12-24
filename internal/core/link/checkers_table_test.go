package link_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// tableCheckers is cleanCheckers for a rulebook kept in tables at the
// repository's root: its rows declare what the files did there, and its
// folders hold code alone.
func tableCheckers() link.CheckerCode {
	in := cleanCheckers()
	in.Files, in.Table = nil, "checkers.jsonl"
	in.Named = []string{"own-plugin", "shared-analyzer"}
	in.Listing = []string{"checkers/own-plugin/plugin.so"}
	in.Rows = []model.CheckerRecord{
		{Name: "own-plugin", Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"},
		{Name: "shared-analyzer", Tool: "lint-a", Publisher: "sam", From: "shared-go"},
	}
	return in
}

// TestTheRowsOfATableDeclareTheCheckerCode (gates.plants.1): the clean control
// has no finding and a declaration for each row; each plant turns on its
// finding, and only it, and no advice names a file the table form lacks.
// Risk: checker code a consumer's tools load that no row lists, or a row that
// takes another rulebook's check under a publisher it doesn't have there.
func TestTheRowsOfATableDeclareTheCheckerCode(t *testing.T) {
	t.Parallel()
	s := checkerSchema(t)
	decls, found := link.Checkers(s, tableCheckers())
	if len(found) != 0 {
		t.Fatalf("the clean control has findings: %+v", found)
	}
	want := []model.Checker{
		{Format: model.FormatVersion, Name: "own-plugin", Tool: "lint-a", Publisher: "alex", Licence: "Apache-2.0"},
		{Format: model.FormatVersion, Name: "shared-analyzer", Tool: "lint-a", Publisher: "sam", From: "shared-go"},
	}
	if !slices.Equal(decls, want) {
		t.Fatalf("the rows declare %+v, want %+v", decls, want)
	}
	for name, c := range map[string]struct {
		plant func(in *link.CheckerCode)
		says  []string
	}{
		"code no row lists": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/stray/stray.so")
		}, []string{"checker code in checkers/stray/ has no declaration, so a consumer's tools would load code the rulebook does not declare (fix: give it a row in checkers.jsonl by its name, tool, publisher and tests"}},
		"code with a row, in a rulebook a folder down": {func(in *link.CheckerCode) {
			in.Named = nil
		}, []string{"checker code in checkers/own-plugin/ stands in the rulebook's own folder, and its row in checkers.jsonl declares checkers/own-plugin/ at the repository's root (fix: move it to checkers/own-plugin/ at the repository's root"}},
		"code straight under checkers/": {func(in *link.CheckerCode) {
			in.Listing = append(in.Listing, "checkers/loose.so")
		}, []string{"stands straight under checkers/"}},
		"a binding that names no row": {func(in *link.CheckerCode) {
			in.Book.Rules[0].Bindings[0].Checker = "ghost-plugin"
		}, []string{"names the checker code ghost-plugin, which the rulebook does not declare"}},
		"a binding of another tool": {func(in *link.CheckerCode) {
			in.Book.Rules[0].Bindings[0].Tool = "lint-b"
		}, []string{"names the checker code own-plugin, which is declared for lint-a"}},
		"an import's check with no row": {func(in *link.CheckerCode) {
			in.Rows = in.Rows[:1]
		}, []string{"the import shared-go brings the checker code shared-analyzer by sam, and this rulebook does not declare it"}},
		"an import's check by another publisher": {func(in *link.CheckerCode) {
			in.Rows[1].Publisher = "kim"
		}, []string{"brings the checker code shared-analyzer by sam, and this rulebook does not declare it", "shared-analyzer by kim is declared from shared-go, which carries no such artifact"}},
		"a row from a rulebook it does not import": {func(in *link.CheckerCode) {
			in.Book.Identity.Imports = nil
		}, []string{"shared-analyzer is declared from shared-go, which the rulebook neither extends nor imports"}},
		"the rulebook's own check by its parent's name": {func(in *link.CheckerCode) {
			in.Rows = append(in.Rows, model.CheckerRecord{Name: "parent-plugin", Tool: "lint-a", Publisher: "alex"})
		}, []string{"parent-plugin is the parent base-go's checker code, and an overlay holds a name its parent carries only by reference from the parent"}},
		"the rulebook's own check by an import's name": {func(in *link.CheckerCode) {
			in.Imports[0].Code = append(in.Imports[0].Code, model.CheckerArtifact{Name: "own-plugin", Publisher: "sam", Tool: "lint-a"})
		}, []string{"own-plugin is this rulebook's own and also shared-go's; a rulebook can hold one"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := tableCheckers()
			c.plant(&in)
			_, found := link.Checkers(s, in)
			var said []string
			for _, f := range found {
				line := f.Entity + ": " + f.Msg + " (fix: " + f.Fix + ")"
				said = append(said, line)
				if strings.Contains(line, "checker.yaml") || strings.Contains(line, "rulebook.yaml") {
					t.Errorf("the finding names a file this rulebook doesn't have: %s", line)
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
