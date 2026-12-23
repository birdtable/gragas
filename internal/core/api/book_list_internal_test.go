package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheDocsExportHoldsAPinnedReleaseToAReleasesList: a release holds files
// of its own and the tables gragas works out. Risk: every export of a project
// with a pinned release ends not ready.
func TestTheDocsExportHoldsAPinnedReleaseToAReleasesList(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		release.RulebookTable: `{"contract":2,"name":"tabled","version":"1.0.0"}` + "\n",
		"changelog.json":      "{}\n",
		"package.json":        "{}\n",
		"proof_cells.jsonl":   "",
	}
	w := porttest.NewWorld(t)
	root := w.Seed("/release", files)
	// the load ends at the store, which is reached only past the list
	reached := errors.New("the store was reached")
	w.SeedStore(porttest.StoreSeed{Fails: reached})
	got := &pinnedRelease{}
	for name, data := range files {
		got.held.List.Files = append(got.held.List.Files, release.Entry{Path: name, Digest: digest.Hex([]byte(data))})
	}
	if _, err := docsRows(t.Context(), w.Ports(), root, model.Book{}, model.ProofGrid{}, got); !errors.Is(err, reached) {
		t.Errorf("docsRows over a pinned release = %v, want the store reached", err)
	}
	if _, err := docsRows(t.Context(), w.Ports(), root, model.Book{}, model.ProofGrid{}, nil); err == nil || errors.Is(err, reached) {
		t.Errorf("docsRows over the same folder as a source = %v, want it refused", err)
	}
}
