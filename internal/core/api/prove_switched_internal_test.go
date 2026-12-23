package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestSwitchingOffTouchesOnlyTheNamedOptionsThatWereOn: the config of a run
// with an option off differs from the job's by that option alone, and the book
// the run was planned from is left as it was.
func TestSwitchingOffTouchesOnlyTheNamedOptionsThatWereOn(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{Bindings: []model.Binding{
		{Tool: "tsc", Key: "strict", Value: true},
		{Tool: "tsc", Key: "other", Value: true},
		{Tool: "tsc", Key: "target", Value: "strict"},
		{Tool: "lint", Key: "strict", Value: true},
	}}}}
	got := switchedOff(book, "tsc", []string{"strict", "target"}).Rules[0].Bindings
	for i, want := range []any{false, true, "strict", true} {
		if got[i].Value != want {
			t.Errorf("binding %d = %v, want %v", i, got[i].Value, want)
		}
	}
	if book.Rules[0].Bindings[0].Value != true {
		t.Error("the book switched off was changed itself")
	}
}
