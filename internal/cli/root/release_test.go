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
		"https://someone:made-up@host.example/r": "(not shown)", "someone:made-up@host.example/r": "(not shown)", "house/@eslint": "house/@eslint",
	} {
		_, err := ownerInputs(model.ReleaseRequest{Checkers: []string{typed}})
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "made-up") {
			t.Errorf("--checker %s: %v, want a refusal that says %s", typed, err, want)
		}
	}
}
