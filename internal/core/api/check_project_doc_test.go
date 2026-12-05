package coreapi_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheProjectDocumentIsTheOneGragasDevReads: the documents cmd/gragas-dev
// holds its self-check reader to (testdata/check) are what ProjectDocOf writes
// for a run that ended done and for one that ended findings. Risk: a reader
// tested against a document the check does not write, so a green check reads
// as red.
func TestTheProjectDocumentIsTheOneGragasDevReads(t *testing.T) {
	t.Parallel()
	for file, word := range map[string]model.Word{"done.json": model.Done, "findings.json": model.Findings} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cmd", "gragas-dev", "testdata", "check", file))
		if err != nil {
			t.Fatal(err)
		}
		want, err := json.Marshal(coreapi.ProjectDocOf(model.ProjectCheck{}, word))
		if err != nil {
			t.Fatal(err)
		}
		var a, b any
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(want, &b); err != nil {
			t.Fatal(err)
		}
		if !jsonEqual(a, b) {
			t.Errorf("%s is %s; ProjectDocOf writes %s", file, raw, want)
		}
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
