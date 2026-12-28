package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestSwitchingTouchesOnlyTheNamedBooleanOptions: the config of a run with an
// option switched differs from the job's by that option alone, true to false
// and false to true, and the book the run was planned from is left as it was.
func TestSwitchingTouchesOnlyTheNamedBooleanOptions(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{Bindings: []model.Binding{
		{Tool: "tsc", Key: "strict", Value: true},
		{Tool: "tsc", Key: "other", Value: true},
		{Tool: "tsc", Key: "target", Value: "strict"},
		{Tool: "lint", Key: "strict", Value: true},
		{Tool: "tsc", Key: "allowUnusedLabels", Value: false},
	}}}}
	got := flipped(book, "tsc", []string{"strict", "target", "allowUnusedLabels"}).Rules[0].Bindings
	for i, want := range []any{false, true, "strict", true, true} {
		if got[i].Value != want {
			t.Errorf("binding %d = %v, want %v", i, got[i].Value, want)
		}
	}
	if book.Rules[0].Bindings[0].Value != true {
		t.Error("the book switched was changed itself")
	}
}

// TestARefusedSwitchedPresetCostsOneCase: a plugin that will not write its
// preset with an option switched leaves that one case uncounted; a fault of our
// own still ends the run.
func TestARefusedSwitchedPresetCostsOneCase(t *testing.T) {
	t.Parallel()
	refused := &presetsRefused{errs: []error{errors.New("refused")}}
	if got := uncountedRefusal(refused); !errors.Is(got, proof.ErrOutput) || !errors.Is(got, refused.errs[0]) {
		t.Errorf("a refusal = %v, want ErrOutput holding the plugin's error", got)
	}
	ours := errors.New("disk")
	if got := uncountedRefusal(ours); errors.Is(got, proof.ErrOutput) || !errors.Is(got, ours) {
		t.Errorf("another fault = %v, want it as it was", got)
	}
}
