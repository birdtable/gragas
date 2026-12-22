package main

import (
	"errors"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheWorldHoldsTheStoreAdapter: the ports main hands the engine carry a
// Store, so a command that needs one finds it; the adapter answers a load of
// no tables with the rulebook's refusal and not a nil panic.
// Planted failure: world leaves Store out, and the test reads a nil port.
func TestTheWorldHoldsTheStoreAdapter(t *testing.T) {
	t.Parallel()
	p := world(nil, config.Config{})
	if p.Store == nil {
		t.Fatal("world: Store = nil, want the adapter")
	}
	if _, err := p.Store.Load(t.Context(), nil, nil, nil, nil); !errors.Is(err, port.ErrRulebookRefused) {
		t.Fatalf("Load of no tables: err = %v, want port.ErrRulebookRefused", err)
	}
}

// TestTheWorldsStoreFillsTheWordTable: every load of the store main
// hands the engine fills the word table.
// Risk: a command searches the words of a rulebook, and the store has none.
func TestTheWorldsStoreFillsTheWordTable(t *testing.T) {
	t.Parallel()
	tables := append(contract.Tables(), contract.CopyTables()...)
	rule := []byte(`{"rule_id":"area.a-rule","statement":"A rule is read.","strength":"must","status":"active","origin":"authored"}` + "\n")
	rb, err := world(nil, config.Config{}).Store.Load(t.Context(), tables, nil, nil, []model.StoreFile{{Name: "rules.jsonl", Data: rule}})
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
