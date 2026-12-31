package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestASwitchLeavesNothingWaiting: a switch applies the whole of the rulebook it
// moves to under its own yes, so no row of the rulebook left stands after it,
// even where the two releases share a version number.
func TestASwitchLeavesNothingWaiting(t *testing.T) {
	t.Parallel()
	w := &upgradeWrite{r: upgradeRead{word: switchWord, lock: &model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Version: "1.0.0",
		}},
		Waits: []model.LockWait{{Rule: "go.errors.1"}},
	}}}
	got, err := w.heldRules(t.Context(), ownSettings{}, pinnedRelease{}, pinnedRelease{pin: pinned{version: "1.0.0"}},
		projectBooked{}, toPlace{})
	if err != nil || len(got) > 0 {
		t.Fatalf("a switch holds %d rows, %v: want none", len(got), err)
	}
}
