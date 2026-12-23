package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
	if len(got[0].Tables) != len(contract.Tables())+len(contract.StandingTables())+len(contract.HistoryTables())+len(contract.CopyTables()) || len(got[0].Files) != 1 || got[0].Files[0].Name != "bindings.jsonl" {
		t.Errorf("the load carries %d tables and files %v", len(got[0].Tables), got[0].Files)
	}
	if len(got[0].Definitions) == 0 {
		t.Error("the load carries no definition")
	}
}

// TestValidateTablesHandsTheStoreTheFilesThereAreAndNamesARefusal: the files
// the root holds are loaded in name order, one that is absent is left out, a
// store's refusal is one finding that carries its words.
// Risk: validate never reaches the store, so a rulebook it refuses passes, or
// a rulebook with no table files is refused for lacking them.
func TestValidateTablesHandsTheStoreTheFilesThereAreAndNamesARefusal(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	root := w.Seed("/book", map[string]string{"rules.jsonl": "{}\n", "bindings.jsonl": "{}\n", "notes.txt": "x"})
	got, err := coreapi.ValidateTables(context.Background(), w.Ports(), root, "")
	if err != nil || len(got) != 0 {
		t.Fatalf("findings %v, err %v; want none", got, err)
	}
	loads := w.StoreLoaded()
	if len(loads) != 1 || len(loads[0].Files) != 2 || loads[0].Files[0].Name != "bindings.jsonl" || loads[0].Files[1].Name != "rules.jsonl" {
		t.Errorf("the store was handed %+v, want bindings.jsonl then rules.jsonl", loads)
	}

	// a Load the store refuses is one finding that carries its words
	w.SeedStore(porttesting.StoreSeed{Refuses: errors.New("a binding sets an option no binding declares")})
	got, err = coreapi.ValidateTables(context.Background(), w.Ports(), root, "")
	if err != nil || len(got) != 1 || !strings.Contains(got[0].Msg, "no binding declares") {
		t.Errorf("findings %v, err %v; want one finding with the store's words", got, err)
	}

	// a context that is over is an error and not a rulebook that passed or
	// one that failed
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := coreapi.ValidateTables(gone, w.Ports(), root, ""); err == nil || got != nil {
		t.Errorf("a context that is over: findings %v, err %v; want an error", got, err)
	}
	// a context that ends while the store loads is the same error, and not a
	// finding about the rulebook
	if got, err := coreapi.ValidateTables(&endsAfterOneLook{Context: context.Background()}, w.Ports(), root, ""); !errors.Is(err, context.Canceled) || got != nil {
		t.Errorf("a context that ends during Load: findings %v, err %v; want an error matching context.Canceled", got, err)
	}
	// the engine's own failure during the load is an error too, not a finding
	w.SeedStore(porttesting.StoreSeed{Fails: errors.New("the store could not start")})
	if got, err := coreapi.ValidateTables(context.Background(), w.Ports(), root, ""); err == nil || got != nil || errors.Is(err, port.ErrRulebookRefused) {
		t.Errorf("an engine failure: findings %v, err %v; want an error that is not a refusal", got, err)
	}
}

// TestValidateTablesSaysTheStoresRefusalUnderTheNamesMask: a caller with no
// CLI above it gets the finding with each listed name and each login
// hidden.
// Risk: the store's words, which quote rows, carry a listed name or a login out.
func TestValidateTablesSaysTheStoresRefusalUnderTheNamesMask(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedOutside("/names", "zorbquux\n")
	w.SeedStore(porttesting.StoreSeed{Refuses: errors.New("the key zorbquux.go.1 stands twice, by someone:zq12pw@host.example")})
	root := w.Seed("/book", map[string]string{"rules.jsonl": "{}\n"})
	got, err := coreapi.ValidateTables(context.Background(), w.Ports(), root, "/names")
	if err != nil || len(got) != 1 || strings.Contains(got[0].Msg, "zorbquux") || strings.Contains(got[0].Msg, "zq12pw") || !strings.Contains(got[0].Msg, "<name>.go.1") {
		t.Errorf("findings %v, err %v; want the name and the login hidden", got, err)
	}
}

// endsAfterOneLook is a context that is live the first time it is asked and
// over every time after.
type endsAfterOneLook struct {
	context.Context
	asked atomic.Bool
}

func (c *endsAfterOneLook) Err() error {
	if c.asked.Swap(true) {
		return context.Canceled
	}
	return nil
}

// TestValidateTablesReadsTheFolderThatHoldsTheRulebookTable: the table files
// are those of the folder with rulebook.jsonl, a refusal there names the
// folder, and two such folders at one depth are an error.
// Risk: a rulebook kept in a folder is never checked, or a stray file at the
// root is checked in its place.
func TestValidateTablesReadsTheFolderThatHoldsTheRulebookTable(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{Refuses: errors.New("rules.jsonl line 2")})
	root := w.Seed("/book", map[string]string{"book/rulebook.jsonl": "{}\n", "book/rules.jsonl": "{}\n", "rules.jsonl": "stray\n"})
	got, err := coreapi.ValidateTables(context.Background(), w.Ports(), root, "")
	if err != nil || len(got) != 1 || !strings.HasPrefix(got[0].Msg, "book: ") {
		t.Fatalf("findings %v, err %v; want one that begins with the folder", got, err)
	}
	loads := w.StoreLoaded()
	if len(loads) != 1 || len(loads[0].Files) != 2 || string(loads[0].Files[1].Data) != "{}\n" {
		t.Errorf("the store was handed %+v, want the folder's two files", loads)
	}
	two := w.Seed("/two", map[string]string{"a/rulebook.jsonl": "{}\n", "b/rulebook.jsonl": "{}\n"})
	if _, err := coreapi.ValidateTables(context.Background(), w.Ports(), two, ""); err == nil || !strings.Contains(err.Error(), "keep one") {
		t.Errorf("err %v, want the two folders named", err)
	}
}

// TestValidateTablesSaysNoListedFolderInAFindingsFile: the file of a refused
// table's finding is a path in the rulebook's folder.
//
// Risk: the message is masked and the path beside it is not. Planted:
// saidWhole leaves File.
func TestValidateTablesSaysNoListedFolderInAFindingsFile(t *testing.T) {
	t.Parallel()
	for how, refusal := range map[string]error{
		"a check's rows": &model.BrokenChecks{Checks: []model.BrokenCheck{{Check: "c", More: 2}}},
	} {
		w := porttesting.NewWorld(t)
		w.SeedOutside("/names", "zorbquux\n")
		w.SeedStore(porttesting.StoreSeed{Refuses: refusal})
		root := w.Seed("/book", map[string]string{"zorbquux/rulebook.jsonl": "{}\n"})
		got, err := coreapi.ValidateTables(context.Background(), w.Ports(), root, "/names")
		if err != nil || len(got) == 0 {
			t.Fatalf("%s: findings %v, err %v; want some", how, got, err)
		}
		for _, f := range got {
			if all := f.Entity + f.File + f.Msg + f.Fix; strings.Contains(all, "zorbquux") || !strings.Contains(f.File, "<name>") {
				t.Errorf("%s: finding %+v, want the folder hidden in its file", how, f)
			}
		}
	}
}
