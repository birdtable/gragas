package coreapi

import (
	"strconv"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestEveryCheckSaysWhichTableItsRowsAreOf: each check of a load reads first
// from a published table, or from rulebook_file, whose rows are said with the
// whole refusal, and names what it selects, so a row it finds can be
// looked for on a line of that table's file.
// Risk: a new check's query takes another shape, and its rows are said with no
// file and no line.
func TestEveryCheckSaysWhichTableItsRowsAreOf(t *testing.T) {
	t.Parallel()
	checks, err := loadChecks()
	if err != nil || len(checks) == 0 {
		t.Fatalf("%d checks, %v", len(checks), err)
	}
	for _, c := range checks {
		table, columns := checkRows(c.Query)
		if contract.TableFiles()[table] == "" && table != "rulebook_file" || len(columns) == 0 {
			t.Errorf("the check %q: table %q, columns %q\n%s", c.Name, table, columns, c.Query)
		}
	}
}

// TestARowIsNamedOnItsOwnLine: a line that does not write a column holds NULL
// there, so an earlier line that shares the others is not the row's.
// Risk: validate names a line that holds nothing wrong.
func TestARowIsNamedOnItsOwnLine(t *testing.T) {
	t.Parallel()
	data := []byte(`{"rule_id":"a.b.1"}` + "\n" + `{"rule_id":"a.b.1","replaced_by_rule_id":"a.b.9"}` + "\n")
	columns := []string{"rule_id", "replaced_by_rule_id"}
	for want, row := range map[int][]string{1: {`"a.b.1"`, "NULL"}, 2: {`"a.b.1"`, `"a.b.9"`}} {
		if got := lineOfRow(data, nullUnwritten("rules"), columns, row); got != want {
			t.Errorf("the row %q is on line %d, want %d", row, got, want)
		}
	}
}

// TestAFindingOfARowSaysOnlyWhatMayBeShown: the row is found on its line by
// the values as read, and said without the one that may not be shown.
// Risk: validate repeats an address with a login in it.
func TestAFindingOfARowSaysOnlyWhatMayBeShown(t *testing.T) {
	t.Parallel()
	const at = "https://someone:kumquat@host.example/r"
	checks := []port.TableCheck{{Name: "one", Query: "SELECT other_rulebook, version FROM rulebook_extends"}}
	files := []model.StoreFile{{Name: "rulebook_extends.jsonl", Data: []byte(`{"other_rulebook":"` + at + `","version":"1"}` + "\n")}}
	refusal := &model.BrokenChecks{Checks: []model.BrokenCheck{{Check: "one", Rows: [][]string{{strconv.Quote(at), `"1"`}}}}}
	got := refusedTables("", files, nil, checks, refusal)
	if want := `the check "one" found this row: (not shown) "1"`; len(got) != 1 || got[0].Line != 1 || got[0].Msg != want {
		t.Errorf("found %+v, want line 1 and %s", got, want)
	}
}

// TestARefusedLoadSaysEveryFinding: an error of a refused load says each
// finding with its file and line. Risk: the second broken row goes unsaid.
func TestARefusedLoadSaysEveryFinding(t *testing.T) {
	t.Parallel()
	got := refusalText([]model.Finding{tableFinding("", "rules.jsonl", 2, "one", ""), tableFinding("", "tags.jsonl", 1, "two", "")})
	if want := "rules.jsonl:2: one; tags.jsonl:1: two"; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

// TestARowOfARuleIsNamedOnTheRulesLine: a check's row of a table filled from
// the rule files is said at its rule's file and line, found by the rule's id.
// Risk: a refused binding names no file.
func TestARowOfARuleIsNamedOnTheRulesLine(t *testing.T) {
	t.Parallel()
	checks := []port.TableCheck{{Name: "one", Query: "SELECT rule_id, n FROM bindings"}}
	sites := map[string]format.Site{"rule:a.b.2": {File: "book/a/b/rules/two.jsonl", Line: 3}}
	refusal := &model.BrokenChecks{Checks: []model.BrokenCheck{{Check: "one", Rows: [][]string{{`"a.b.2"`, `"1"`}}}}}
	got := refusedTables("book", nil, sites, checks, refusal)
	if len(got) != 1 || got[0].File != "book/a/b/rules/two.jsonl" || got[0].Line != 3 {
		t.Errorf("found %+v, want line 3 of the second rule file", got)
	}
}
