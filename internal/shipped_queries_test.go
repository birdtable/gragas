package internal

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/query"
	_ "github.com/duckdb/duckdb-go/v2" // the driver go-sql's check opens its parser through

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/host/assets"
)

// shippedSQL is the SQL of every query gragas ships, by file and name: each
// row of each file of the assets' queries folder. A file with no row, and a
// row with no name or no SQL, fails the test.
func shippedSQL(t *testing.T) map[string]string {
	t.Helper()
	shipped := assets.New()
	files, err := shipped.List("queries")
	if err != nil || len(files) == 0 {
		t.Fatalf("the shipped query files = %q, %v; want some", files, err)
	}
	out := map[string]string{}
	for _, file := range files {
		data, err := shipped.Read(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimSpace(string(data)) == "" {
			t.Errorf("%s holds no query", file)
			continue
		}
		for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
			var row struct{ Name, SQL string }
			if err := json.Unmarshal([]byte(line), &row); err != nil || row.Name == "" || row.SQL == "" {
				t.Errorf("%s: the row %q = %+v, %v; want a name and its SQL", file, line, row, err)
				continue
			}
			out[file+" "+row.Name] = row.SQL
		}
	}
	return out
}

// TestEveryQueryAndViewGragasShipsPassesTheCheckBeforeAQuery holds that go-sql
// takes each shipped query and each view's definition for one SELECT that only
// reads, which is what the store asks of it before it runs or makes one. The
// control is a write inside a WITH, which the same check refuses.
// Risk: a new go-sql refuses a function or a kind of query that a shipped
// query uses, and the command that asks it is refused for every user.
func TestEveryQueryAndViewGragasShipsPassesTheCheckBeforeAQuery(t *testing.T) {
	t.Parallel()
	asked := shippedSQL(t)
	views := link.Definitions()
	if len(views) == 0 {
		t.Error("the link context defines no view")
	}
	for _, v := range views {
		asked["view "+v.Name] = v.Query
	}
	for name, q := range asked {
		if err := query.OneSelect(t.Context(), q); err != nil {
			t.Errorf("%s: %v, want it taken for one SELECT", name, err)
		}
	}
	if err := query.OneSelect(t.Context(), "WITH d AS (DELETE FROM rules RETURNING rule_id) SELECT * FROM d"); !errors.Is(err, query.ErrNotOneSelect) {
		t.Errorf("a write inside a WITH: %v, want ErrNotOneSelect", err)
	}
}
