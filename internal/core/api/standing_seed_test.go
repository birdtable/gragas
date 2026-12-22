package coreapi_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"encoding/json"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// seedStanding has the world's store answer the read of rule_standing with one
// row a line, "<rule> <standing> [<mark>...]". The stand-in derives nothing:
// that the view says these of its rows is proven on the real store.
func seedStanding(w *porttest.World, lines ...string) {
	rows := model.StoreRows{Columns: []string{"rule_id", "standing", "is_trial", "is_blocked", "is_unproven"}}
	for _, line := range lines {
		f := strings.Fields(line)
		marked := func(m model.Mark) bool { return slices.Contains(f[2:], string(m)) }
		rows.Rows = append(rows.Rows, []any{f[0], f[1], marked(model.MarkTrial), marked(model.MarkBlocked), marked(model.MarkUnproven)})
	}
	w.SeedStore(porttest.StoreSeed{Selects: map[string]model.StoreRows{
		"SELECT rule_id, standing, is_trial, is_blocked, is_unproven FROM rule_standing": rows,
	}})
}

// seedFixtureStanding seeds the standings the base fixture's golden bundle
// holds, of its rules.
func seedFixtureStanding(t *testing.T, w *porttest.World) {
	t.Helper()
	data, err := os.ReadFile("testdata/bundle-fixture-base.golden")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Rules []struct {
			ID, Standing string
			Marks        []string
		} `json:"rules"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range doc.Rules {
		lines = append(lines, strings.Join(append([]string{r.ID, r.Standing}, r.Marks...), " "))
	}
	seedStanding(w, append(lines, "base.errors.3 planned")...)
}

// seedPlanned seeds every rule id the worlds of these tests write as planned,
// for a test that reads no standing. A row of a rule the book has not is not read.
func seedPlanned(w *porttest.World) {
	var lines []string
	for _, concern := range []string{"go.errors", "go.layout", "go.naming", "std.errors", "house.errors", "base.errors"} {
		for _, n := range []string{"1", "2", "3", "4", "5"} {
			lines = append(lines, concern+"."+n+" planned")
		}
	}
	seedStanding(w, lines...)
}
