package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestRulebookFoldersAreSafeAndApart: a rulebook's folder leads nowhere, holds
// no character a disk refuses, and is no other's on a disk that folds case.
// Risk: a release's files written outside the page, or over another's.
func TestRulebookFoldersAreSafeAndApart(t *testing.T) {
	t.Parallel()
	taken := map[string]bool{}
	var got []string
	for _, name := range []string{"../x", "org/book", "a:b", "a-b", "Book", "book", "..", "@@"} {
		got = append(got, rulebookFolder(name, taken))
	}
	want := []string{"x", "org-book", "a-b", "a-b-2", "book", "book-2", "rulebook", "rulebook-2"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("folders %q, want %q", got, want)
	}
}

// TestAnObservedLineLinksALaterRuleAtItsOwnSite: an entry held by a later
// rulebook's rule links that rulebook's page and explorer, under its own id.
// Risk: the first rulebook's site is linked for another's rule.
func TestAnObservedLineLinksALaterRuleAtItsOwnSite(t *testing.T) {
	t.Parallel()
	r := &projectRead{idx: project.Index{DocsURL: "https://first.example/d", ExplorerURL: "https://first.example/x",
		Others: map[string]project.Site{"a:b": {DocsURL: "https://second.example/d", ExplorerURL: "https://second.example/x"}},
		Preset: []project.IndexBinding{{Rule: "a:b:go.errors.1", Tool: "lint", Target: "source", Key: "k"}}}}
	got := r.observed("lint", "source", model.Observation{Key: "k"})
	if got.Page != "https://second.example/d/go.errors.1" || got.Explorer != "https://second.example/x#/rules/go.errors.1" {
		t.Errorf("linked at %q and %q", got.Page, got.Explorer)
	}
}
