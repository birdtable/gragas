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

// TestReleaseShowsAnOverlaysChain: the plan of an overlay names its layers, the
// parent first, counts what each did to an entry, and lists the second set of
// numbers apart from the first; a rulebook that is no overlay has no such block.
// Risk: the owner reads the overlay's own numbers as those of what a project
// gets.
func TestReleaseShowsAnOverlaysChain(t *testing.T) {
	t.Parallel()
	half, one := 0.5, 1.0
	var plan coreapi.ReleasePlan
	plan.Bundle.Health = []model.BundleNumber{{Name: "rules-held", Value: &one}}
	chain := func(p coreapi.ReleasePlan) []string {
		blocks := releaseBlocks(p, "")
		at := slices.IndexFunc(blocks, func(b model.Block) bool {
			h, ok := b.(model.Heading)
			return ok && h.Text == "chain"
		})
		if at < 0 {
			return nil
		}
		l, _ := blocks[at+1].(model.List)
		return l.Items
	}
	if got := chain(plan); got != nil {
		t.Errorf("a rulebook with no parent has the chain %q", got)
	}
	plan.Bundle.Resolved = model.Resolved{Layers: []string{"base", "house", "bare"}, Entries: []model.ResolvedEntry{
		{Layer: "base", How: model.ResolvedSet}, {Layer: "house", How: model.ResolvedExcluded},
		{Layer: "house", How: model.ResolvedSet}, {Layer: "base", How: model.ResolvedSet},
		{Layer: "house", How: model.ResolvedChanged},
	}}
	plan.Bundle.HealthResolved = []model.BundleNumber{{Name: "rules-held", Value: &half}, {Name: "completeness", Reason: model.HealthNoHistory}}
	want := []string{"base, then house, then bare", "entries by base: 2 set", "entries by house: 1 set, 1 changed, 1 excluded",
		"entries by bare: none", "rules-held: 0.5", "completeness: the parent's release holds no history"}
	if got := chain(plan); !slices.Equal(got, want) {
		t.Errorf("the chain says %q, want %q", got, want)
	}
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

// TestReleaseShowsWhatItIsToldWith: the plan lists the bindings that ship
// without a proof, five of them and the count of the rest, then every other
// line, and has no such block where there is none. Risk: a person says yes to
// a release without reading that a binding ships unproven.
func TestReleaseShowsWhatItIsToldWith(t *testing.T) {
	t.Parallel()
	plan := coreapi.ReleasePlan{Unproven: []string{"a", "b", "c", "d", "e", "f", "g"}, Told: []string{"the bump is major"}}
	want := []string{"a", "b", "c", "d", "e", "and 2 more without a proof: gragas coverage lists every rule's standing, gragas check what it finds", "the bump is major"}
	has := func(p coreapi.ReleasePlan, items []string) bool {
		return slices.ContainsFunc(releaseBlocks(p, ""), func(b model.Block) bool {
			l, ok := b.(model.List)
			return ok && slices.Equal(l.Items, items)
		})
	}
	if !has(plan, want) {
		t.Errorf("no list of the plan is %q:\n%+v", want, releaseBlocks(plan, ""))
	}
	if !has(coreapi.ReleasePlan{Unproven: []string{"a"}}, []string{"a"}) {
		t.Errorf("one binding is not listed:\n%+v", releaseBlocks(coreapi.ReleasePlan{Unproven: []string{"a"}}, ""))
	}
	for _, b := range releaseBlocks(coreapi.ReleasePlan{}, "") {
		if h, ok := b.(model.Heading); ok && h.Text == "told" {
			t.Error("a release told nothing has a told block")
		}
	}
}
