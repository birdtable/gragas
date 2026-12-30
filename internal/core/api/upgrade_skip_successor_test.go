package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestASkipOfAReplacedRuleLeavesItsSuccessorIn: an upgrade that replaces a rule
// left out of the whole project says the line is redundant and keeps the pin's
// bytes (spec S71): no exception moves to another rule without its person.
func TestASkipOfAReplacedRuleLeavesItsSuccessorIn(t *testing.T) {
	t.Parallel()
	const line = `{"rule": "std.errors.3","reason":"r"}`
	u := upMovedWith(t, line)
	_, said := upSaid(t, u)
	if !slices.ContainsFunc(said[project.UpgradeRekeyed], func(s string) bool {
		return strings.Contains(s, "std.errors.3") && strings.Contains(s, "redundant")
	}) {
		t.Errorf("the plan does not call the skip redundant: %q", said)
	}
	w := upWorld(t, u)
	if out := planned(t, w, u).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	if got, want := upFiles(w)[pinFile], skippedPin("1.2.0", line); got != want {
		t.Errorf("the pin is\n%s\nwant\n%s", got, want)
	}
}
