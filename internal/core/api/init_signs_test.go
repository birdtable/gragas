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

// TestSeePartsSaysWhatTheTrackedFilesShow: each part seen has its line and its
// tick, and where the files cannot be listed it is said and nothing is ticked.
// Risk: init takes a part nobody was told of.
func TestSeePartsSaysWhatTheTrackedFilesShow(t *testing.T) {
	t.Parallel()
	c := coreapi.ProjectChoices{
		Layers: []model.LayerChoice{{Slug: "language", Parts: []model.PartChoice{{Slug: "go"}, {Slug: "ts"}, {Slug: "react"}}}},
		Book:   model.Book{Signs: []model.Sign{{Part: "go", Pattern: "**/go.mod"}, {Part: "react", Dependency: "react"}}},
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
