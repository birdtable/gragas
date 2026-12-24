package coreapi

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheStoreIsLoadedWithTheContractsTablesAndTheLinksViews: the binding hands
// the Store the contract context's tables and checks and the link context's
// views with the files it was given.
// Risk: a command reads a rulebook with the tables of an older contract.
func TestTheStoreIsLoadedWithTheContractsTablesAndTheLinksViews(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	load := storeLoad(w.Ports())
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
	held, err := contract.LoaderChecks()
	if err != nil {
		t.Fatal(err)
	}
	if len(got[0].Tables) != len(contract.Tables())+len(contract.StandingTables())+len(contract.HistoryTables())+len(contract.CopyTables())+len(contract.LineTables()) || len(got[0].Checks) != len(contract.TableChecks())+len(held)+len(contract.RulebookFileChecks())+1 || len(got[0].Definitions) != len(link.StandingDefinitions()) {
		t.Errorf("the store took %d tables, %d checks and %d definitions, want the contract's and the link's", len(got[0].Tables), len(got[0].Checks), len(got[0].Definitions))
	}
	if len(got[0].Files) != 1 || got[0].Files[0].Name != "rules.jsonl" {
		t.Errorf("the store took the files %v, want the one given", got[0].Files)
	}
}
