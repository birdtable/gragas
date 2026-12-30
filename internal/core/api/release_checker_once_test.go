package coreapi_test

import (
	"encoding/json"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestACheckerWithARowAndADeclarationFileIsListedOnce: a release lists its
// checkers from the rows of checkers.jsonl, and a checker.yaml left in a
// checker's folder declares nothing, whatever it says. Risk: one checker
// counted twice by whoever reads the list.
func TestACheckerWithARowAndADeclarationFileIsListedOnce(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorldOf(t, "package wrap\n", map[string]string{
		"checkers/house-eslint/checker.yaml": "format: 3\nname: house-eslint\ntool: golangci-lint\npublisher: other\n",
	})
	var log struct {
		Releases []struct {
			Code []struct{ Name, Tool, Publisher string } `json:"checker_code"`
		}
	}
	for _, f := range plannedOf(t, w, ask).Files {
		if f.Path == coreapi.FolderChangelog {
			if err := json.Unmarshal(f.Data, &log); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(log.Releases) != 1 {
		t.Fatalf("the changelog lists %d releases", len(log.Releases))
	}
	var listed []string
	for _, c := range log.Releases[0].Code {
		listed = append(listed, c.Name+" "+c.Tool+" "+c.Publisher)
	}
	want := []string{"go-analyzers golangci-lint alex", "house-eslint eslint alex", "wrapcheck-plugin golangci-lint alex"}
	if !slices.Equal(listed, want) {
		t.Errorf("the release lists %q; want %q", listed, want)
	}
}
