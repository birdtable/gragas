package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestARuleNotTakenFromABaseSaysWhoDidNotTakeIt: a row of a rule a rulebook
// did not take from its base names the rulebook; it has no reason.
// Risk: the rule reads as an unknown one.
func TestARuleNotTakenFromABaseSaysWhoDidNotTakeIt(t *testing.T) {
	t.Parallel()
	rows := []differenceRow{{Rulebook: "middle", Rule: "go.errors.2", Kind: project.DiffNotTaken}}
	got := leftOutByBase(rows, "go.errors.2", func(word string) string { return word })
	if want := "not taken from its base by middle"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
