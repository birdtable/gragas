package internal

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/dev/layers"
)

// TestTheCountsOwnerTextIsTheGeneratorsForEveryRow: for each row of
// gate/shared.json that is banned and bans a call, the count that leaves a
// row's owner exclusion out takes out the one exclusion the generator
// rendered for that owner and no other, so the filter's text is the
// generator's, row by row. An exclusion the generator renders for a package
// the row allows, or for test files, is not the owner's: it stays counted as
// debt. Risk: the two spell the owner text two ways, and a row's owner
// exclusion becomes debt, or a hand-written one passes as the owner's.
func TestTheCountsOwnerTextIsTheGeneratorsForEveryRow(t *testing.T) {
	s, _ := sharedRegistry(t)
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(repoLintConfig)))
	if err != nil {
		t.Fatal(err)
	}
	rows := audit.CountOf(audit.Doc{Path: repoLintConfig, Text: string(text)}, []audit.Counting{{
		Configs:    []string{repoLintConfig},
		Exclusions: [][]string{{"linters", "exclusions", "rules"}},
	}})
	held := 0
	for _, c := range s.Rows {
		if !c.Banned() || !slices.ContainsFunc(c.Primitives, func(p layers.Primitive) bool { return p.Call != "" }) {
			continue
		}
		held++
		got := audit.WithoutOwners(rows, []audit.SharedOwner{{Row: c.Name, Package: c.Owner}})
		want := 1
		if c.NoOwnerCalls {
			want = 0 // the generator renders none for an owner that makes none of the calls
		}
		if len(rows)-len(got) != want {
			t.Errorf("row %s: the count left out %d of the lint file's exclusions for its owner %s, want the %d the generator renders", c.Name, len(rows)-len(got), c.Owner, want)
		}
		// An allowed package's exclusion is rendered in the owner's form, so the
		// same filter would take it out if it were handed that package as an owner;
		// it is not, so it stays counted: only the owner is exempt.
		for _, a := range c.Allow {
			if left := audit.WithoutOwners(rows, []audit.SharedOwner{{Row: c.Name, Package: a.Package}}); len(left) != len(rows)-1 {
				t.Errorf("row %s: the lint file holds no one exclusion in the owner's form for the allowed package %s", c.Name, a.Package)
			}
		}
	}
	if held == 0 {
		t.Error("no row of the registry is banned and bans a call: the check read nothing")
	}
}
