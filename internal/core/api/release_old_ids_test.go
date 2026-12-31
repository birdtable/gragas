package coreapi_test

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPlanThatDropsAnOldIDIsRefused: the plan of a release compares the old
// ids of its rules with those of the release before. Risk: a release ships
// under which a project's line names no rule.
func TestAPlanThatDropsAnOldIDIsRefused(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	w.Seed(string(ask.Root), chainBook(t, "1.3.0", [2]string{`"id":"base.errors.1"`, `"id":"base.errors.1","aliases":["base.errors.9"]`}))
	keptAsTables(t, w, ask.Root)
	first := plannedOf(t, w, ask)
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, first); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	ask.Previous = path.Join(releaseOut, first.Version)
	w.Seed(string(ask.Root), chainBook(t, "1.3.0", [2]string{`"remedy":"Return the error you were given."`, `"remedy":"Return the error you were handed."`}))
	keptAsTables(t, w, ask.Root)
	got, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if !slices.ContainsFunc(got.Refused, func(r model.BundleRefusal) bool { return strings.Contains(r.Why, "base.errors.9 is gone") }) {
		t.Errorf("refused %v, want the old id named", got.Refused)
	}
}

// TestAReleaseLetsItsBaseGoBackWithARuleRenamedBetweenTheTwo: the release
// before stood on a later release of the base, which had renamed a rule, and
// this one goes back to the release where the rule has the id it had. Risk: a
// rulebook can never leave a release of its base.
func TestAReleaseLetsItsBaseGoBackWithARuleRenamedBetweenTheTwo(t *testing.T) {
	t.Parallel()
	earlier := baseOfACheck(t, nil, nil)
	later := maps.Clone(earlier)
	later["rulebook.json"] = strings.Replace(later["rulebook.json"], `"0.9.0"`, `"0.10.0"`, 1)
	const id = `"id":"go.errors.2"`
	renamed := 0
	for name, text := range later {
		if strings.HasSuffix(name, ".jsonl") && strings.Contains(text, id) && strings.Contains(name, "/rules/") {
			later[name] = strings.Replace(text, id, `"id":"go.errors.22","aliases":["go.errors.2"]`, 1)
			renamed++
		}
	}
	if renamed != 1 {
		t.Fatalf("the base holds the rule in %d files, want 1", renamed)
	}
	_, before := releasedOver(t, later, testedAs())
	pw, releases := overTheBase(t, earlier, func(b *model.Book) { b.Identity.Version = "1.1.0" })
	ask := planAsk(t, pw.root, releases)
	ask.Previous = "/previous"
	pw.w.Seed(ask.Previous, before)
	plan, err := coreapi.PlanRelease(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	if len(plan.Refused) > 0 {
		t.Errorf("refused: %+v", plan.Refused)
	}
}
