package contract

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// loaderChecks is the list, or a failed test.
func loaderChecks(t *testing.T) []port.TableCheck {
	t.Helper()
	checks, err := LoaderChecks()
	if err != nil {
		t.Fatal(err)
	}
	return checks
}

// TestEachLoaderCheckIsDeclaredOverTheTables: each has a name of its own, a
// comment and a SELECT ending in ;, over declared tables only. Its rows are
// broken by hand against the store in cmd/gragas.
// Risk: a check reads a table that was renamed, or two checks share a name and
// a refusal does not say which rule was broken.
func TestEachLoaderCheckIsDeclaredOverTheTables(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, c := range TableChecks() {
		seen[c.Name] = true
	}
	for _, c := range loaderChecks(t) {
		if seen[c.Name] {
			t.Errorf("check %q is named twice", c.Name)
		}
		seen[c.Name] = true
		if c.Name == "" || c.Comment == "" || !strings.HasPrefix(c.Query, "SELECT ") || !strings.HasSuffix(c.Query, ";") {
			t.Errorf("check %q lacks a name, a comment or a SELECT ending in ;", c.Name)
		}
		for _, name := range tablesRead(c.Query) {
			if !slices.Contains(declared(), name) {
				t.Errorf("check %q reads %s, which no table declares", c.Name, name)
			}
		}
	}
}

// TestEveryForeignKeyHasALoaderCheck: the list holds a check of each foreign
// key of the tables, answering rows and not their count.
// Risk: a key is declared and no load holds a row to it.
func TestEveryForeignKeyHasALoaderCheck(t *testing.T) {
	t.Parallel()
	refs, err := References()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if !slices.ContainsFunc(loaderChecks(t), func(c port.TableCheck) bool {
			return strings.Contains(c.Name, r.Name) && strings.HasPrefix(c.Query, `SELECT c."`)
		}) {
			t.Errorf("the key %s has no check that answers rows", r.Name)
		}
	}
	if len(refs) == 0 {
		t.Error("the tables declare no key")
	}
}
