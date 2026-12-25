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

// TestAReleasesFileHasEveryEntry: the release's build request holds each rule
// of each entry it was given, whatever the rule's paths and exemptions say, and
// a package of the kind an exemption names still leaves that rule out. Risk: a
// release ships a preset with a rule missing, and every project that takes the
// file is held to less than the book says.
func TestAReleasesFileHasEveryEntry(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		{ID: "go.plain.1"},
		{ID: "go.paths.1", Scope: &model.RuleScope{Paths: []string{"app/**"}}},
		{ID: "go.kind.1", Exemptions: []model.Exemption{{Kinds: []string{"library"}}}},
		{ID: "go.lifted.1", Exemptions: []model.Exemption{{Paths: []string{"gen/**"}}}},
	}}
	entry := func(key string, rules ...model.RuleID) link.Entry {
		return link.Entry{Binding: model.Binding{Tool: "standin", Target: "source", Key: key, Severity: "error"}, Rules: rules}
	}
	entries := []link.Entry{entry("a", "go.plain.1", "go.paths.1"), entry("b", "go.kind.1"), entry("c", "go.lifted.1")}
	m := plugin.Tool{ToolVersions: ">=1.0.0 <2.0.0", Build: &plugin.ManifestBuild{}}
	req, _, err := releaseBuild(port.Ports{}, "", book, "standin", m, entries)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range req.Packages[0].Entries {
		for _, id := range e.Rules {
			got = append(got, e.Key+" "+string(id))
		}
	}
	slices.Sort(got)
	want := []string{"a go.paths.1", "a go.plain.1", "b go.kind.1", "c go.lifted.1"}
	if !slices.Equal(got, want) {
		t.Errorf("the release's request holds %q, want %q", got, want)
	}
	pkgs, err := buildPackages(book, "standin", []unit{{dir: "lib", scope: project.ScopeFrom([]string{"kind:library"})}}, entries)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range pkgs[0].Entries {
		if e.Key == "b" {
			t.Errorf("a package of the exempt kind holds %+v", e)
		}
	}
}
