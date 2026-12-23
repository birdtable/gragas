package audit_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// A form is read where one of its globs matches, and a glob that cannot be
// parsed matches nothing.
func TestAFormIsReadWhereAGlobOfItsMatches(t *testing.T) {
	t.Parallel()
	for claim, c := range map[string]struct {
		glob, path string
		want       bool
	}{
		"a name is read in any folder":       {"*.go", "a/b/c.go", true},
		"a name that does not match":         {"*.go", "a/b/c.ts", false},
		"a glob with a folder reads by path": {"a/*.go", "a/c.go", true},
		"and not in another folder":          {"a/*.go", "b/c.go", false},
		"a glob that cannot be parsed":       {"a//*.go", "a/c.go", false},
	} {
		if got := audit.ReadsForm(model.CommentForm{Files: []string{c.glob}}, c.path); got != c.want {
			t.Errorf("%s: %q reads %q = %t", claim, c.glob, c.path, got)
		}
	}
}
