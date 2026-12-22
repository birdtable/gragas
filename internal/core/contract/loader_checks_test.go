package contract

import (
	"slices"
	"strings"
	"testing"
)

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
	for _, c := range LoaderChecks() {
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
