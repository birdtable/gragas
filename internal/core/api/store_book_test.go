package coreapi

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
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
	root := w.Seed("/book", map[string]string{"book/rulebook.json": WholeRulebookRow(), "book/lang/go/rules/style.jsonl": "{}\n"})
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

// TestARuleStandsOnItsLineOfItsRuleFile: a rule's site is its own rule file
// and the line in it, past blank lines, not a line of the files joined.
// Risk: a finding about a rule names no file, or another rule's line.
func TestARuleStandsOnItsLineOfItsRuleFile(t *testing.T) {
	t.Parallel()
	const one, two = "book/core/base/rules/general.jsonl", "book/language/go/rules/errors.jsonl"
	files := []model.StoreFile{
		{Name: "tags.jsonl", Data: []byte(`{"id":"a.b.9"}` + "\n")},
		{Name: format.RuleLinesFile, Data: []byte(`{"id":"a.b.1","review_by":"2027-01-01"}` + "\n" + `{"id":"a.b.2"}` + "\n\n" + `{"id":"a.b.3"}` + "\n"),
			From: []model.FileLines{{Path: "core/base/rules/general.jsonl", Lines: 1}, {Path: "language/go/rules/errors.jsonl", Lines: 3}}},
	}
	got, err := ruleSites("book", files)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]format.Site{"rule:a.b.1": {File: one, Line: 1}, "rule:a.b.2": {File: two, Line: 1}, "rule:a.b.3": {File: two, Line: 3}}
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
	for _, bad := range []string{"{", "1 2", "1e100000", `{"a":[1e-100000]}`, "1" + strings.Repeat("0", 800) + "e-800"} {
		if _, err := jsonValue(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

// TestAFindingOfARuleInTheSecondRuleFileNamesThatFile: the lint's and the
// terms' findings stand on the rule's own file and line, the finding of
// ids.lock names the rule it lacks, and a line that is no JSON is named where
// it stands.
// Risk: a finding names a file no folder holds.
func TestAFindingOfARuleInTheSecondRuleFileNamesThatFile(t *testing.T) {
	t.Parallel()
	const two = "book/language/go/rules/errors.jsonl"
	from := []model.FileLines{{Path: "core/base/rules/general.jsonl", Lines: 1}, {Path: "language/go/rules/errors.jsonl", Lines: 2}}
	lines := model.StoreFile{Name: format.RuleLinesFile, From: from,
		Data: []byte(`{"id":"base.general.1"}` + "\n\n" + `{"id":"go.errors.1"}` + "\n")}
	sites, err := ruleSites("book", []model.StoreFile{lines})
	if err != nil {
		t.Fatal(err)
	}
	w := porttesting.NewWorld(t)
	root := w.Seed("/", map[string]string{"book/ids.lock": "base.general.1\n"})
	l := format.Loaded{Dir: "book", Book: model.Book{Rules: []model.Rule{
		{ID: "base.general.1", Statement: "Say why."},
		{ID: "go.errors.1", Statement: "We say {nowhere} why."},
	}}}
	if err := format.CheckTables(w.Ports().Tree, root, &l, sites); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		msg, file string
		line      int
	}{
		{"says we or our", two, 2},
		{"the term {nowhere} is not defined", two, 2},
		{"go.errors.1 is not in ids.lock", "book/ids.lock", 0},
	} {
		if !slices.ContainsFunc(l.Findings, func(f format.Finding) bool {
			return strings.Contains(f.Msg, want.msg) && f.File == want.file && f.Line == want.line
		}) {
			t.Errorf("findings %+v, want %q at %s:%d", l.Findings, want.msg, want.file, want.line)
		}
	}
	lines.Data = []byte(`{"id":"base.general.1"}` + "\n\n" + `{"id":` + "\n")
	if _, err := ruleSites("book", []model.StoreFile{lines}); err == nil || !strings.Contains(err.Error(), two+":2:") {
		t.Errorf("err %v, want line 2 of %s", err, two)
	}
}

// WholeRulebookRow is a rulebook.json with every key it cannot do without, so
// that what a load says of it is the store's.
func WholeRulebookRow() string {
	var keys []string
	for _, key := range contract.RulebookRequired() {
		keys = append(keys, strconv.Quote(key)+":0")
	}
	return "{" + strings.Join(keys, ",") + "}\n"
}
