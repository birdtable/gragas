package coreapi

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestARefusedStoreFormBookIsOneFindingThatNamesItsFolder: a folder that holds
// the rulebook table's file is loaded through the Store, and what the Store
// refuses is one finding in its words, after the folder's name.
// Risk: a rulebook the store refuses loads as an empty one and passes.
func TestARefusedStoreFormBookIsOneFindingThatNamesItsFolder(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{Refuses: errors.New("rules.jsonl line 2")})
	root := w.Seed("/book", map[string]string{"book/rulebook.jsonl": "{}\n", "book/rules.jsonl": "{}\n"})
	got, err := LoadBook(context.Background(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) != 1 || got.Findings[0].Entity != TablesEntity || !strings.HasPrefix(got.Findings[0].Msg, "book: ") || !strings.Contains(got.Findings[0].Msg, "rules.jsonl line 2") {
		t.Errorf("findings %v, want one with the folder and the store's words", got.Findings)
	}
	if got.Dir != "book" || len(got.Book.Rules) != 0 {
		t.Errorf("folder %q with %d rules, want book and none", got.Dir, len(got.Book.Rules))
	}
}

// TestARuleStandsOnItsLineOfTheRulesTable: a rule's site is the table file and
// line that hold its row, past blank lines and columns the site does not read.
// Risk: a finding about a rule points at another rule's row.
func TestARuleStandsOnItsLineOfTheRulesTable(t *testing.T) {
	t.Parallel()
	files := []model.StoreFile{
		{Name: "bindings.jsonl", Data: []byte(`{"rule_id":"a.b.9"}` + "\n")},
		{Name: "rules.jsonl", Data: []byte(`{"rule_id":"a.b.1","review_by":"2027-01-01"}` + "\n\n" + `{"rule_id":"a.b.2"}` + "\n")},
	}
	got, err := ruleSites("book", files)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]format.Site{"rule:a.b.1": {File: "book/rules.jsonl", Line: 1}, "rule:a.b.2": {File: "book/rules.jsonl", Line: 3}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("sites %v, want %v", got, want)
	}
}

// TestATableCellsNumbersAreWholeWhereTheyCanBe: a binding's value and options
// hold a whole number as an int64, as the loader of rulebook files gave it.
// Risk: a value of 3 is rendered into a tool's settings as 3.0.
func TestATableCellsNumbersAreWholeWhereTheyCanBe(t *testing.T) {
	t.Parallel()
	got, err := jsonValue(`{"a":3,"b":[1.5,"x",true,null]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"a": int64(3), "b": []any{1.5, "x", true, nil}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("value %#v, want %#v", got, want)
	}
	for _, bad := range []string{"{", "1 2"} {
		if _, err := jsonValue(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}
