package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleOfAKindIsUndecidedWhereNoKindIsNamed: undecided with no kind, and
// not where one is named, nor for a file the rule's paths leave out. Planted
// failures: the kind is not asked, or the paths are not.
func TestARuleOfAKindIsUndecidedWhereNoKindIsNamed(t *testing.T) {
	t.Parallel()
	row := project.IndexRow{ID: "go.errors.4", ScopeKinds: []string{"cli"}, Scope: []string{"cmd/**"}}
	none := project.ScopeFrom(model.DeclaredTags([]string{"go"}, nil))
	cli := project.ScopeFrom(model.DeclaredTags([]string{"go"}, []string{"cli"}))
	for _, c := range []struct {
		name string
		sc   project.Scope
		file string
		want bool
	}{
		{"no kind, the package", none, "", true},
		{"no kind, a file the paths reach", none, "cmd/main.go", true},
		{"no kind, a file they leave out", none, "web/main.go", false},
		{"a kind named", cli, "cmd/main.go", false},
	} {
		if got := undecidedFor(c.sc, row, "", c.file); got != c.want {
			t.Errorf("%s: undecided = %v, want %v", c.name, got, c.want)
		}
	}
}
