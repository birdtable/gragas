package guard_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/guard"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheFieldsTableDropsColumnsInTheOrderTheMeasuresFileLists: the drop
// order the journeys' testdata/table-measures.json lists for the guard's table
// of lifecycle fields, tail included, is the one the priorities lead gives its
// columns make: the lowest first, the later of equals first, the first column
// in no order. The narrow pty runs of the owner journey exercise only the
// prefix (M2-17). Risk: a priority in lead moves, the file does
// not, and the narrow check bounds a column that no longer goes when it says.
func TestTheFieldsTableDropsColumnsInTheOrderTheMeasuresFileLists(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "journeys", "testdata", "table-measures.json"))
	if err != nil {
		t.Fatal(err)
	}
	// The other fields of the file are term's, held in internal/host/term.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("the journeys' table-measures.json: %v", err)
	}
	var orders []struct {
		Titles []string `json:"titles"`
		Order  []string `json:"order"`
	}
	if err := json.Unmarshal(raw["orders"], &orders); err != nil {
		t.Fatalf("the journeys' table-measures.json: orders: %v", err)
	}

	g, ref := status()
	s := &session{guard: g, ref: ref}
	if code := guard.Edit(t.Context(), s); code != exit.Refused || len(s.ending.Lead) != 2 {
		t.Fatalf("code %d, ending %+v: want a refusal with the table", code, s.ending)
	}
	table := s.ending.Lead[1].(model.Table)
	titles := make([]string, len(table.Columns))
	priority := make([]int, len(table.Columns))
	for i, c := range table.Columns {
		titles[i], priority[i] = c.Title, c.Priority
	}
	for i := 1; i < len(priority); i++ {
		if priority[0] < priority[i] {
			t.Errorf("lead gives column %q priority %d, below column %q's %d; the listed orders leave the first column out as the last to go", titles[0], priority[0], titles[i], priority[i])
		}
	}
	idx := make([]int, 0, len(titles)-1)
	for i := 1; i < len(titles); i++ {
		idx = append(idx, i)
	}
	sort.SliceStable(idx, func(a, b int) bool {
		if priority[idx[a]] != priority[idx[b]] {
			return priority[idx[a]] < priority[idx[b]]
		}
		return idx[a] > idx[b]
	})
	want := make([]string, len(idx))
	for i, c := range idx {
		want[i] = titles[c]
	}
	held := 0
	for _, o := range orders {
		if !slices.Equal(o.Titles, titles) {
			continue // another command's table, held where it is built
		}
		held++
		if !slices.Equal(o.Order, want) {
			t.Errorf("table-measures.json lists the fields table's drop order as %v; lead's priorities %v make it %v", o.Order, priority, want)
		}
	}
	if held != 1 {
		t.Errorf("table-measures.json lists %d orders for the fields table's columns %v; want one", held, titles)
	}
}
