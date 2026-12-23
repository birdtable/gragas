package coreapi

import (
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheInlineDataLimitIsTheBudgetsRow: the number the program carries, and
// the handbook prints, is page-inline-data of gate/budgets.yaml.
func TestTheInlineDataLimitIsTheBudgetsRow(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../../gate/budgets.yaml")
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile(`(?s)- id: page-inline-data\n.*?\n    limit: ([0-9]+)\n`).FindSubmatch(data)
	if row == nil {
		t.Fatal("gate/budgets.yaml has no limit for page-inline-data")
	}
	if got := strconv.Itoa(model.InlineDataLimit); got != string(row[1]) {
		t.Errorf("model.InlineDataLimit is %s, and page-inline-data is %s", got, row[1])
	}
}

// TestOnlyAStandalonePageCanHoldTooMuch: the other forms keep their data
// beside the page, whatever its size.
func TestOnlyAStandalonePageCanHoldTooMuch(t *testing.T) {
	t.Parallel()
	const limit = model.InlineDataLimit
	for name, c := range map[string]struct {
		packaging    string
		rows, report int
		want         bool
	}{
		"a page at the limit":           {"standalone", limit, 0, false},
		"a page one over it":            {"standalone", limit + 1, 0, true},
		"small rows and a large report": {"standalone", 1, limit, true},
		"rows and report that just fit": {"standalone", 1, limit - 1, false},
		"data beside a page":            {"iframe", limit + 1, 0, false},
		"data beside none":              {"element", limit + 1, 0, false},
	} {
		if got := overInline(c.packaging, c.rows, c.report); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
