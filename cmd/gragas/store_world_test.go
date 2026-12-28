package main

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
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
	p := testWorld(t, nil, config.Config{})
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
	tables := slices.Concat(contract.Tables(), contract.CopyTables(), contract.LineTables())
	rule := []byte(`{"rule_id":"area.a-rule","statement":"A rule is read.","strength":"must","status":"active","origin":"authored"}` + "\n")
	rb, err := testWorld(t, nil, config.Config{}).Store.Load(t.Context(), tables, nil, nil, []model.StoreFile{{Name: "rules.jsonl", Data: rule}})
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

// TestATagOfNoRuleIsRefusedByItsKey: the fill of the word table runs before the
// checks, so a row of rule_tags that names no rule, an empty id among them,
// gives it no word, and the load is refused as the rulebook's, by the key.
// Risk: validate ends as a failure of the program, and names no file or key,
// where the rulebook has a row to mend. Planted: the fill reading rule_tags
// without the rules.
func TestATagOfNoRuleIsRefusedByItsKey(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"", "area.no-rule"} {
		files := []model.StoreFile{
			{Name: "dimensions.jsonl", Data: []byte(`{"description":"d","dimension_id":"language","when_missing":"nothing"}` + "\n")},
			{Name: "tags.jsonl", Data: []byte(`{"description":"d","dimension_id":"language","tag_id":"language:go"}` + "\n")},
			{Name: "tag_terms.jsonl", Data: []byte(`{"tag_id":"language:go","term":"golang"}` + "\n")},
			{Name: "rule_tags.jsonl", Data: []byte(`{"rule_id":"` + id + `","tag_id":"language:go"}` + "\n")},
		}
		err := coreapi.ValidateRulebook(t.Context(), testWorld(t, nil, config.Config{}).Store, files)
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "rule_tags(rule_id)") {
			t.Errorf("a tag of the rule %q: err = %v, want the rulebook refused by the key rule_tags(rule_id)", id, err)
		}
	}
}

// TestTheWorldsStoreTakesTheConfiguredMounts is a Bind plant, as the store's
// own: with the temp folder on a disk mounted nosuid, the store main makes
// loads a rulebook once GRAGAS_MOUNTS, or the mounts key, names the disk.
// Risk: every command that loads a rulebook is refused there, with a fix line
// that names the setting the person already set. Planted: main handing the
// store no mounts.
func TestTheWorldsStoreTakesTheConfiguredMounts(t *testing.T) {
	// asked before BindRun: the mount it closes is closed before the look
	configtest.NoOpenFiles(t)
	trusttest.BindRun(t, trusttest.Nosuid, func(entry, dir string) {
		for _, name := range configtest.TempNames(t) {
			t.Setenv(name, dir)
		}
		tables := slices.Concat(contract.Tables(), contract.CopyTables(), contract.LineTables())
		rb, err := testWorld(t, nil, config.Config{Mounts: []string{entry}}).Store.Load(t.Context(), tables, nil, nil, nil)
		if err != nil {
			t.Fatalf("a load with the temp folder on a disk the mounts name: %v", err)
		}
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
}
