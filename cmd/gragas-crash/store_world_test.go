package main

import (
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheWorldsStoreFillsTheWordTable: the crash program's
// store fills the word table on every load, as cmd/gragas's does.
// Risk: a command searches the words of a rulebook, and the store has none.
func TestTheWorldsStoreFillsTheWordTable(t *testing.T) {
	t.Parallel()
	tables := slices.Concat(contract.Tables(), contract.CopyTables(), contract.LineTables())
	rule := []byte(`{"rule_id":"area.a-rule","statement":"A rule is read.","strength":"must","status":"active","origin":"authored"}` + "\n")
	rb, err := world(nil, config.Config{}, fixedClock{}, &bounds{}).Store.Load(t.Context(), tables, nil, nil, []model.StoreFile{{Name: "rules.jsonl", Data: rule}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	got, err := rb.Select(t.Context(), "SELECT occurrences FROM words WHERE item_id = 'area.a-rule' AND word = 'rule'")
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]any{{int64(2)}}; !reflect.DeepEqual(got.Rows, want) {
		t.Errorf("the word table answers %v, want %v", got.Rows, want)
	}
}
