package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestABrokenChecksRowIsSaidCellByCell: a cell that may not be shown is said
// so, and the check's name and the row's other cells stay, as the rows do.
// Risk: a refusal repeats an address with a login in it, or hides the row.
func TestABrokenChecksRowIsSaidCellByCell(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ cell, want string }{
		"a name":                     {`"base"`, `"base"`},
		"an address with a login":    {`"https://someone:kumquat@host.example/r"`, "(not shown)"},
		"an address with a query":    {`"host.example/r?token=kumquat"`, "(not shown)"},
		"no address, with a %":       {`"50% of it"`, "(not shown)"},
		"a path with a %":            {`"/books/50%"`, `"/books/50%"`},
		"no value":                   {"NULL", "NULL"},
		"a value said by its length": {"a value of 201 bytes", "a value of 201 bytes"},
	} {
		row := []string{`"a.b.1"`, c.cell, `"2"`}
		broken := &model.BrokenChecks{Checks: []model.BrokenCheck{{Check: "one", Rows: [][]string{row}, More: 1}}}
		if got, want := broken.Error(), `the check "one" found a row: "a.b.1" `+c.want+` "2" and 1 more`; got != want {
			t.Errorf("%s: said %s, want %s", name, got, want)
		}
		if row[1] != c.cell {
			t.Errorf("%s: the row now holds %s, want it as read", name, row[1])
		}
	}
}
