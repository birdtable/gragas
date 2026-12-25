package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestBuildPackagesBelowTheRoot names a package's folder from the repository's
// root and keeps a rule's own paths.
func TestBuildPackagesBelowTheRoot(t *testing.T) {
	book := model.Book{Rules: []model.Rule{{ID: "web.paths", Scope: &model.RuleScope{Paths: []string{"app/web/src/**"}}}}}
	got, err := buildPackages(book, "lint", []unit{{dir: "app/web", scope: project.ScopeFrom([]string{"part:web"})}}, []link.Entry{{Rules: []model.RuleID{"web.paths"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Folder != "app/web" || len(got[0].Entries) != 1 || !slices.Equal(got[0].Entries[0].Files, []string{"app/web/src/**"}) {
		t.Errorf("got %+v", got)
	}
}
