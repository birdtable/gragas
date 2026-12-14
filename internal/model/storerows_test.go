package model_test

import (
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
)

// TestAStoreRowsCellIsOneOfFiveTypes: nil, string, int64, float64 and bool
// pass; a []byte, a time.Time, an int and a row of the wrong width are refused,
// each naming its place. Planted: each of those, one at a time.
func TestAStoreRowsCellIsOneOfFiveTypes(t *testing.T) {
	t.Parallel()
	ok := model.StoreRows{Columns: []string{"a", "b", "c", "d", "e"}, Rows: [][]any{{nil, "s", int64(1), 1.5, true}}}
	if err := ok.Check(); err != nil {
		t.Errorf("Check of the five types = %v, want nil", err)
	}
	for name, cell := range map[string]any{"[]uint8": []byte("x"), "time.Time": time.Unix(0, 0), "int": 1} {
		got := model.StoreRows{Columns: []string{"a"}, Rows: [][]any{{"ok"}, {cell}}}.Check()
		if got == nil || !strings.Contains(got.Error(), "row 1, cell 0 is a "+name) {
			t.Errorf("Check with a %s = %v, want row 1, cell 0 named", name, got)
		}
	}
	if got := (model.StoreRows{Columns: []string{"a", "b"}, Rows: [][]any{{"x"}}}).Check(); got == nil || !strings.Contains(got.Error(), "row 0 has 1 cells for 2 columns") {
		t.Errorf("Check of a short row = %v", got)
	}
}
