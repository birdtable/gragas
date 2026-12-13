package coreapi_test

import (
	"context"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestValidateHandsTheStoreTheTablesTheChecksAndTheViews: validate loads the
// rulebook through the store with every published table, every table check
// (the option checks among them) and every definition, and the files as they
// are.
// Risk: validate loads with no checks, so a binding that leaves out a required
// option or sets one it does not declare is never refused.
func TestValidateHandsTheStoreTheTablesTheChecksAndTheViews(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	files := []model.StoreFile{{Name: "bindings.jsonl", Data: []byte("{}\n")}}
	if err := coreapi.ValidateRulebook(context.Background(), w.Ports().Store, files); err != nil {
		t.Fatal(err)
	}
	got := w.StoreLoaded()
	if len(got) != 1 {
		t.Fatalf("%d loads, want 1", len(got))
	}
	names := map[string]bool{}
	for _, c := range got[0].Checks {
		names[c.Name] = true
	}
	for _, want := range []string{"a binding sets every option it requires", "a binding sets only the options it declares"} {
		if !names[want] {
			t.Errorf("the load carries no check %q", want)
		}
	}
	if len(got[0].Tables) != len(contract.Tables()) || len(got[0].Files) != 1 || got[0].Files[0].Name != "bindings.jsonl" {
		t.Errorf("the load carries %d tables and files %v", len(got[0].Tables), got[0].Files)
	}
	if len(got[0].Definitions) == 0 {
		t.Error("the load carries no definition")
	}
}
