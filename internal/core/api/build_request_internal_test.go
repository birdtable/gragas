package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestBuildPackagesBelowTheRoot names a package's folder from the repository's
// root and keeps a rule's own paths.
func TestBuildPackagesBelowTheRoot(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "web.paths", Scope: &model.RuleScope{Paths: []string{"app/web/src/**"}}}}}
	got, err := buildPackages(book, "lint", []unit{{dir: "app/web", scope: project.ScopeFrom([]string{"part:web"})}}, []link.Entry{{Rules: []model.RuleID{"web.paths"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Folder != "app/web" || len(got[0].Entries) != 1 || !slices.Equal(got[0].Entries[0].Files, []string{"app/web/src/**"}) {
		t.Errorf("got %+v", got)
	}
}

// TestARuleExemptForAKindIsLeftOutInThatKindsPackage. Risk: the release's file
// loses a rule that only some kind is let off, or a package of that kind is
// held to it.
func TestARuleExemptForAKindIsLeftOutInThatKindsPackage(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Exemptions: []model.Exemption{{Kinds: []string{"library"}, Reason: "r"}}}}}
	entries := []link.Entry{{Binding: model.Binding{Tool: "lint", Key: "k", Severity: model.SeverityError}, Rules: []model.RuleID{"go.a.1"}}}
	release, _, err := releaseBuild(port.Ports{}, "", book, "lint", plugin.Tool{ToolVersions: ">=1.0.0", Build: &plugin.ManifestBuild{}}, entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(release.Packages) != 1 || len(release.Packages[0].Entries) != 1 {
		t.Errorf("the release asks for %+v, want the entry", release.Packages)
	}
	units := []unit{{dir: "lib", scope: project.Scope{Parts: []string{"go"}, Kinds: []string{"library"}}}, {dir: "svc", scope: project.Scope{Parts: []string{"go"}, Kinds: []string{"service"}}}}
	got, err := buildPackages(book, "lint", units, entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(got[0].Entries) != 0 || len(got[1].Entries) != 1 {
		t.Errorf("got %+v, want the entry in svc alone", got)
	}
}
