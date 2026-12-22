package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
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
