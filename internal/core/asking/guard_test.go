package asking

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheGuardCutsByRowsAndAlwaysMovesOn: an answer within the guard is whole,
// one over it is cut at a row with the count of all rows, a row over the guard
// by itself is still given, and the pages together are the answer.
// Risk: a cut that loses a row, or a continuation that never ends.
func TestTheGuardCutsByRowsAndAlwaysMovesOn(t *testing.T) {
	t.Parallel()
	rows := model.StoreRows{Columns: []string{"a"}, Rows: [][]any{{"one one one"}, {"two two two"}, {"six"}}}
	if got, cut := Guard(rows, 0, 100); cut != nil || len(got.Rows) != 3 {
		t.Errorf("within the guard: %d rows, cut %+v", len(got.Rows), cut)
	}
	for _, limit := range []int{1, 4, 7} {
		var all [][]any
		for from := 0; from < len(rows.Rows); {
			got, cut := Guard(rows, from, limit)
			if len(got.Rows) == 0 || cut == nil || cut.From != from || cut.Total != 3 || cut.Limit != limit {
				t.Fatalf("limit %d from %d: %d rows, cut %+v", limit, from, len(got.Rows), cut)
			}
			all, from = append(all, got.Rows...), from+len(got.Rows)
		}
		if !reflect.DeepEqual(all, rows.Rows) {
			t.Errorf("limit %d: the pages hold %v", limit, all)
		}
	}
	if got, cut := Guard(rows, 3, 100); len(got.Rows) != 0 || cut == nil || cut.From != 3 {
		t.Errorf("past the last row: %d rows, cut %+v", len(got.Rows), cut)
	}
}
