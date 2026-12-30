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
	release, _, err := releaseBuild(book, "lint", plugin.Tool{ToolVersions: ">=1.0.0", Build: &plugin.ManifestBuild{}}, nil, entries)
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

// TestAProjectBelowTheRootIsAskedForFromTheRepositorysRoot: a project in a
// folder of its repository sends that folder, and a rule's files and exempt
// files as the rulebook wrote them, from the repository's root, none moved
// under the project's folder. Risk: a rule that holds in some files is left out
// of every file.
func TestAProjectBelowTheRootIsAskedForFromTheRepositorysRoot(t *testing.T) {
	t.Parallel()
	units, _, _, err := projectUnits(t.Context(), port.Ports{}, nil, project.Loaded{Folder: "svc", Pin: model.Pin{Tags: []string{"part:web"}}}, ProjectAsk{}, project.Implications{})
	if err != nil {
		t.Fatal(err)
	}
	book := model.Book{Rules: []model.Rule{{ID: "web.some", Scope: &model.RuleScope{Paths: []string{"svc/src/**"}}, Exemptions: []model.Exemption{{Paths: []string{"svc/src/gen/**"}, Reason: "r"}}}}}
	got, err := buildPackages(book, "lint", units, []link.Entry{{Rules: []model.RuleID{"web.some"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Folder != "svc" || len(got[0].Entries) != 1 {
		t.Fatalf("got %+v, want one package at svc with the entry", got)
	}
	if e := got[0].Entries[0]; !slices.Equal(e.Files, []string{"svc/src/**"}) || !slices.Equal(e.Exempt, []string{"svc/src/gen/**"}) {
		t.Errorf("files %q and exempt %q, want both from the repository's root as written", e.Files, e.Exempt)
	}
}

// TestTheEntriesOfSixProjectsNameTheRulesInScope: what a plugin is asked to
// write for a linter file names the rules the one answer puts in scope, which
// status and explain are held to in the same six projects. Planted failure: a
// build that reads the part alone, or keeps an undecided rule.
func TestTheEntriesOfSixProjectsNameTheRulesInScope(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		{ID: "go.a.1"},
		{ID: "go.a.2", Scope: &model.RuleScope{Kinds: []string{"service"}}},
		{ID: "go.a.3", Exemptions: []model.Exemption{{Kinds: []string{"library"}, Reason: "r"}}},
		{ID: "web.a.1"},
	}}
	var entries []link.Entry
	for _, r := range book.Rules {
		entries = append(entries, link.Entry{Binding: model.Binding{Tool: "lint", Key: string(r.ID), Severity: model.SeverityError}, Rules: []model.RuleID{r.ID}})
	}
	for _, c := range []struct {
		name         string
		parts, kinds []string
		want         []string
	}{
		{"a service", []string{"go"}, []string{"service"}, []string{"go.a.1", "go.a.2", "go.a.3"}},
		{"a library", []string{"go"}, []string{"library"}, []string{"go.a.1"}},
		{"no kind", []string{"go"}, nil, []string{"go.a.1"}},
		{"two kinds", []string{"go"}, []string{"library", "service"}, []string{"go.a.1", "go.a.2", "go.a.3"}},
		{"a web page", []string{"web"}, []string{"service"}, []string{"web.a.1"}},
		{"two parts", []string{"go", "web"}, []string{"library"}, []string{"go.a.1", "web.a.1"}},
	} {
		scope := project.ScopeFrom(model.DeclaredTags(c.parts, c.kinds))
		got, err := buildPackages(book, "lint", []unit{{dir: ".", scope: scope}}, entries)
		if err != nil {
			t.Fatal(err)
		}
		var named, inScope []string
		for _, e := range got[0].Entries {
			named = append(named, e.Rules...)
		}
		for _, r := range book.Rules {
			if scope.Applies(r).Verdict == project.InScope {
				inScope = append(inScope, string(r.ID))
			}
		}
		slices.Sort(named)
		if !slices.Equal(named, c.want) || !slices.Equal(inScope, c.want) {
			t.Errorf("%s: the entries name %q and the answer holds %q, want %q", c.name, named, inScope, c.want)
		}
	}
}
