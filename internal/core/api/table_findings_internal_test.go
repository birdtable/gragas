package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// TestEveryCheckSaysWhichTableItsRowsAreOf: each check of a load reads first
// from a published table and names what it selects, so a row it finds can be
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
		if contract.TableFiles()[table] == "" || len(columns) == 0 {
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

// TestARefusedLoadSaysEveryFinding: an error of a refused load says each
// finding with its file and line. Risk: the second broken row goes unsaid.
func TestARefusedLoadSaysEveryFinding(t *testing.T) {
	t.Parallel()
	got := refusalText([]model.Finding{tableFinding("", "rules.jsonl", 2, "one", ""), tableFinding("", "tags.jsonl", 1, "two", "")})
	if want := "rules.jsonl:2: one; tags.jsonl:1: two"; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}
