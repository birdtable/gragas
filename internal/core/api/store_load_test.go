package coreapi

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheStoreIsLoadedWithTheContractsTablesAndTheLinksViews: the binding hands
// the Store the contract context's tables and checks and the link context's
// views with the files it was given, and a run with no Store is refused by name.
// Risk: a command reads a rulebook with the tables of an older contract, or
// with no store, and answers an empty book.
func TestTheStoreIsLoadedWithTheContractsTablesAndTheLinksViews(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	load, err := storeLoad(w.Ports())
	if err != nil {
		t.Fatal(err)
	}
	files := []model.StoreFile{{Name: "rules.jsonl", Data: []byte("")}}
	rb, err := load(context.Background(), files)
	if err != nil {
		t.Fatal(err)
	}
	if err := rb.Close(); err != nil {
		t.Fatal(err)
	}
	got := w.StoreLoaded()
	if len(got) != 1 {
		t.Fatalf("the store took %d loads, want 1", len(got))
	}
	if len(got[0].Tables) != len(contract.Tables()) || len(got[0].Checks) != len(contract.TableChecks()) || len(got[0].Definitions) != len(link.Definitions()) {
		t.Errorf("the store took %d tables, %d checks and %d definitions, want the contract's and the link's", len(got[0].Tables), len(got[0].Checks), len(got[0].Definitions))
	}
	if len(got[0].Files) != 1 || got[0].Files[0].Name != "rules.jsonl" {
		t.Errorf("the store took the files %v, want the one given", got[0].Files)
	}
	if _, err := storeLoad(port.Ports{}); !errors.Is(err, ErrNoStore) {
		t.Errorf("a run with no Store was %v, want ErrNoStore", err)
	}
}
