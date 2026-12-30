package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestSeenNamesThePartsTheFilesShow: a part is seen where a file matches one of
// its signs, a file counts once, and no sign that matches nothing names a part.
// Risk: init proposes a part a project has no file of, or misses one it has.
func TestSeenNamesThePartsTheFilesShow(t *testing.T) {
	t.Parallel()
	signs := []model.Sign{
		{Tag: "web", Pattern: "**/*.tsx"},
		{Tag: "go", Pattern: "**/go.mod"},
		{Tag: "go", Pattern: "**/*.mod"},
		{Tag: "sql", Pattern: "**/*.sql"},
	}
	got := project.Seen(signs, "", []string{"ui/b.tsx", "svc/go.mod", "go.mod", "ui/a.tsx"}, nil)
	want := []project.SeenTag{{Tag: "go", File: "go.mod", More: 1}, {Tag: "web", File: "ui/a.tsx", More: 1}}
	if !slices.Equal(got, want) {
		t.Errorf("Seen = %+v, want %+v", got, want)
	}
}

// TestSeenNamesThePartsTheDependenciesShow: a dependency of a manifest shows a
// part, the line names it, and a manifest that shows a part twice counts once.
// Risk: a part with no file of its own is never proposed.
func TestSeenNamesThePartsTheDependenciesShow(t *testing.T) {
	t.Parallel()
	signs := []model.Sign{
		{Tag: "react", Dependency: "react"},
		{Tag: "react", Dependency: "react-dom"},
		{Tag: "ts", Dependency: "typescript"},
		{Tag: "ts", Pattern: "**/package.json"},
	}
	got := project.Seen(signs, "", []string{"package.json"}, []project.Dependency{
		{Name: "react-dom", Manifest: "package.json"},
		{Name: "react", Manifest: "package.json"},
		{Name: "typescript", Manifest: "package.json"},
		{Name: "reactive", Manifest: "a/package.json"},
	})
	want := []project.SeenTag{{Tag: "react", File: "package.json", Dependency: "react-dom"}, {Tag: "ts", File: "package.json"}}
	if !slices.Equal(got, want) {
		t.Errorf("Seen = %+v, want %+v", got, want)
	}
	// a manifest outside the pin's folder shows nothing
	if got := project.Seen(signs, "app", nil, []project.Dependency{{Name: "react", Manifest: "package.json"}}); len(got) != 0 {
		t.Errorf("Seen of a manifest outside the pin's folder = %+v, want none", got)
	}
}

func TestTickAddsTheSeenPartsAndTakesNoneOff(t *testing.T) {
	t.Parallel()
	cs := []model.LayerChoice{{Slug: "l", Parts: []model.PartChoice{{Slug: "go"}, {Slug: "ts", On: true}, {Slug: "sql"}}}}
	got := project.Ticked(project.Tick(cs, []project.SeenTag{{Dimension: "part", Tag: "go"}, {Dimension: "library", Tag: "sql"}}))
	if !slices.Equal(got, []string{"go", "ts"}) {
		t.Errorf("Tick then Ticked = %v, want go and ts", got)
	}
	if cs[0].Parts[0].On {
		t.Error("Tick changed the picker given")
	}
}
