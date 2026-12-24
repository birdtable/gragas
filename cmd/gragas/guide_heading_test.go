package main

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestAGuideSectionIsHeadedByItsWordsAlone: a section of a guide is headed by
// the words after its marks, so that its anchor is theirs and a rule cited
// there stands under it. Risk: the marks are part of the heading.
func TestAGuideSectionIsHeadedByItsWordsAlone(t *testing.T) {
	t.Parallel()
	store := hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	rb, err := store.Load(t.Context(), slices.Concat(contract.Tables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), nil, nil, []model.StoreFile{
		{Name: "guide_files.jsonl", Data: []byte(`{"part":"go","body":"# Guide\n\n## Wrapping\n\nProse.\n"}` + "\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	got, err := rb.Select(t.Context(), "SELECT heading FROM document_sections ORDER BY n")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 2 || got.Rows[0][0] != "Guide" || got.Rows[1][0] != "Wrapping" {
		t.Errorf("headings = %v; want Guide, Wrapping", got.Rows)
	}
}
