package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseWritesItsVersionAndTestedSetIntoTheTables: the one row of the
// rulebook table takes the version and the oldest engine and keeps every other
// column, the tables of what was tested are replaced whole in the order of
// names, and a file that would not change is not written.
// Risk: a release rewrites the rulebook's row and loses a column, and the
// store refuses the rulebook from then on.
func TestAReleaseWritesItsVersionAndTestedSetIntoTheTables(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	root := w.Seed("/book", map[string]string{
		"book/rulebook.jsonl":     `{"name":"base","version":"1.0.0","min_engine":"0.1.0","review_days":90,"docs_url":null}` + "\n",
		"book/tested_tools.jsonl": `{"tool_id":"lint","version":"1.0.0"}` + "\n",
	})
	b := writtenBook{format.Loaded{Dir: "book"}}
	tested := &model.Tested{MinEngine: "0.2.0", Tools: []model.Version{{Name: "vet", Version: "2"}, {Name: "lint", Version: "1.1.0"}}, Adapters: []model.Version{{Name: "vet-adapter", Version: "3"}, {Name: "lint", Version: "1.0.0"}}}
	got, err := b.releaseTargets(w.Ports().Tree, root, "1.1.0", tested)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"book/rulebook.jsonl":        `{"docs_url":null,"min_engine":"0.2.0","name":"base","review_days":90,"version":"1.1.0"}` + "\n",
		"book/tested_tools.jsonl":    `{"tool_id":"lint","version":"1.1.0"}` + "\n" + `{"tool_id":"vet","version":"2"}` + "\n",
		"book/tested_adapters.jsonl": `{"name":"lint","version":"1.0.0"}` + "\n" + `{"name":"vet-adapter","version":"3"}` + "\n",
	}
	if len(got) != len(want) {
		t.Fatalf("%d writes, want the %d files that change", len(got), len(want))
	}
	for _, g := range got {
		// a table with no file yet is written over nothing
		if string(g.Data) != want[g.Path] || g.Before == "" && g.Path != "book/tested_adapters.jsonl" {
			t.Errorf("%s over %q:\n%swant\n%s", g.Path, g.Before, g.Data, want[g.Path])
		}
	}
	tested.Kits = []model.Version{{Name: "kit", Version: "1"}}
	if _, err := b.releaseTargets(w.Ports().Tree, root, "1.1.0", tested); err == nil {
		t.Error("a tested kit, which no table holds, was dropped without a word")
	}
}
