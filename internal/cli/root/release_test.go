package root

import (
	"slices"
	"strings"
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

// TestACheckerThatNamesNoFolderIsNotShownAsAnAddress: a --checker with no
// folder is refused by what was typed, and never by an address with a login,
// one with no scheme too. Planted failure: the value printed as typed.
func TestACheckerThatNamesNoFolderIsNotShownAsAnAddress(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{
		"https://someone:made-up@host.example/r": "(not shown)", "someone:made-up@host.example/r": "(not shown)", "house/@team": "house/@team",
	} {
		_, err := ownerInputs(model.ReleaseRequest{Checkers: []string{typed}})
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "made-up") {
			t.Errorf("--checker %s: %v, want a refusal that says %s", typed, err, want)
		}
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
