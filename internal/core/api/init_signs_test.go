package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// listsOnly is a history that lists files and answers nothing else.
type listsOnly struct {
	port.History
	paths []string
}

func (manifests) Module(model.Root, string) (string, error) { return "", nil }

func (h listsOnly) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	var out []model.Entry
	for _, p := range h.paths {
		out = append(out, model.Entry{Path: p})
	}
	return out, nil
}

// manifests answers the dependencies of the paths it holds, and refuses one.
type manifests map[string][]string

func (m manifests) Read(_ model.Root, p string) ([]model.Dependency, error) {
	if p == "bad/package.json" {
		return nil, errors.New(p + ": not a package.json")
	}
	var out []model.Dependency
	for _, name := range m[p] {
		out = append(out, model.Dependency{Name: name})
	}
	return out, nil
}

func (m manifests) Requires(string, []byte) (model.DependencyManifest, bool, error) {
	return model.DependencyManifest{}, false, nil
}

// TestSeePartsSaysWhatTheTrackedFilesShow: each part seen has its line and its
// tick, and where the files cannot be listed it is said and nothing is ticked.
// Risk: init takes a part nobody was told of.
func TestSeePartsSaysWhatTheTrackedFilesShow(t *testing.T) {
	t.Parallel()
	c := coreapi.ProjectChoices{
		Layers: []model.LayerChoice{{Slug: "language", Parts: []model.PartChoice{{Slug: "go"}, {Slug: "ts"}, {Slug: "react"}}}},
		Book:   model.Book{Signs: []model.Sign{{Dimension: "part", Tag: "go", Pattern: "**/go.mod"}, {Dimension: "part", Tag: "react", Dependency: "react"}}},
	}
	said := func(s string) string { return s }
	choices, lines, found := coreapi.SeeParts(t.Context(), "/proj", func() (port.History, error) {
		return listsOnly{paths: []string{"go.mod", "sdk/go.mod", "a.md", "bad/package.json", "web/package.json"}}, nil
	}, manifests{"web/package.json": {"react"}}, c, said)
	if !found || !slices.Equal(lines, []string{
		"read the dependencies of bad/package.json: bad/package.json: not a package.json; no part is proposed from it",
		"go: seen in go.mod and 1 more",
		"react: seen in web/package.json (depends on react)",
	}) || !slices.Equal(coreapi.TickedParts(choices), []string{"go", "react"}) {
		t.Errorf("SeeParts = %v, %q, %v", choices, lines, found)
	}
	choices, lines, found = coreapi.SeeParts(t.Context(), "/proj", func() (port.History, error) { return nil, errors.New("no git") }, nil, c, said)
	if found || len(lines) != 1 || len(coreapi.TickedParts(choices)) != 0 {
		t.Errorf("SeeParts with no history = %v, %q, %v", choices, lines, found)
	}
}

// TestSeeOtherTagsSaysWhatTheTrackedFilesShow: each tag seen that is no part
// has its line, a kind by its name and another as dimension:name, a manifest
// that was not read is said, and so is a list of files that could not be had; a
// release with no such sign says nothing. Planted failures: a line is dropped,
// the kind is said with its dimension, or a part is named.
func TestSeeOtherTagsSaysWhatTheTrackedFilesShow(t *testing.T) {
	t.Parallel()
	c := coreapi.ProjectChoices{Book: model.Book{Signs: []model.Sign{
		{Dimension: model.KindDimension, Tag: "cli", Pattern: "**/main.go"},
		{Dimension: model.KindDimension, Tag: "service", Dependency: "express"},
		{Dimension: "library", Tag: "http", Dependency: "express"},
		{Dimension: model.PartDimension, Tag: "go", Pattern: "**/main.go"},
	}}}
	said := func(s string) string { return s }
	open := func() (port.History, error) {
		return listsOnly{paths: []string{"main.go", "cmd/main.go", "bad/package.json", "web/package.json"}}, nil
	}
	deps := manifests{"web/package.json": {"express"}}
	want := []string{
		"read the dependencies of bad/package.json: bad/package.json: not a package.json; no tag is proposed from it",
		"proposed: kind:cli, seen in cmd/main.go and 1 more",
		"proposed: kind:service, seen in web/package.json (depends on express)",
		"proposed: library:http, seen in web/package.json (depends on express)",
	}
	if _, lines := coreapi.SeeOtherTags(t.Context(), "/proj", open, deps, c, said); !slices.Equal(lines, want) {
		t.Errorf("SeeOtherTags = %q, want %q", lines, want)
	}
	none := func() (port.History, error) { return nil, errors.New("no git") }
	want = []string{"the tracked files could not be listed, so no tag is proposed from them"}
	if _, lines := coreapi.SeeOtherTags(t.Context(), "/proj", none, nil, c, said); !slices.Equal(lines, want) {
		t.Errorf("SeeOtherTags with no history = %q, want %q", lines, want)
	}
	if _, lines := coreapi.SeeOtherTags(t.Context(), "/proj", open, deps, coreapi.ProjectChoices{}, said); lines != nil {
		t.Errorf("SeeOtherTags with no sign = %q, want none", lines)
	}
}
