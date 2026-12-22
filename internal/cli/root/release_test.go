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

// TestReleaseSaysHowManyResultsItLeftOut: the plan's proof list counts the
// results left out as out of date and says the pass rate does not count
// them, and says nothing when none was. Risk: a pass rate read as covering
// every binding.
func TestReleaseSaysHowManyResultsItLeftOut(t *testing.T) {
	t.Parallel()
	for n, want := range map[int][]string{
		0: {"0 cells"},
		2: {"0 cells", "left out as out of date: 2 results, which proof_pass_rate does not count: gragas prove --apply"},
	} {
		blocks := releaseBlocks(coreapi.ReleasePlan{LeftOut: n}, "")
		if !slices.ContainsFunc(blocks, func(b model.Block) bool {
			l, ok := b.(model.List)
			return ok && slices.Equal(l.Items, want)
		}) {
			t.Errorf("%d left out: no list of the plan is %q:\n%+v", n, want, blocks)
		}
	}
}
