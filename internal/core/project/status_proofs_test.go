package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestStatusSaysThatAReleaseHoldsNoProofs: status lists what it did not check
// for a release with no proof grid, and says nothing of it otherwise. Risk: a
// standing read as proved where nothing was.
func TestStatusSaysThatAReleaseHoldsNoProofs(t *testing.T) {
	t.Parallel()
	for _, none := range []bool{true, false} {
		got := project.Status(project.StatusInput{NoProofs: none})
		if slices.Contains(got.NotChecked, project.NotCheckedProofs) != none {
			t.Errorf("status with no proofs %v lists %q", none, got.NotChecked)
		}
	}
}
