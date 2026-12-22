package root

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestReleasePrintsWhyAHealthNumberIsAbsent: the plan's proof list has a line
// for each health number: its value, a 0 too, or the reason it has none. Risk:
// an absent number is left out or shown as 0, and the owner says yes to a
// release that claims less, or worse, than they read.
func TestReleasePrintsWhyAHealthNumberIsAbsent(t *testing.T) {
	t.Parallel()
	half, zero := 0.5, 0.0
	var plan coreapi.ReleasePlan
	plan.Bundle.Health = []model.BundleNumber{
		{Name: "rules-held", Value: &half},
		{Name: "attention-size", Value: &zero},
		{Name: "review-currency", Reason: "no live rule has a review-by"},
	}
	want := []string{"0 cells", "rules-held: 0.5", "attention-size: 0", "review-currency: no live rule has a review-by"}
	for _, b := range releaseBlocks(plan, "") {
		if l, ok := b.(model.List); ok && slices.Equal(l.Items, want) {
			return
		}
	}
	t.Errorf("no list of the plan is %q:\n%+v", want, releaseBlocks(plan, ""))
}
