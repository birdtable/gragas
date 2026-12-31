package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// reportedPin is a pin at 1.0.0 that puts base.errors.9 at report until a day
// after the run's.
func reportedPin() string {
	return strings.Replace(upPin("1.0.0"), "{", `{"level":[{"for":"rule:base.errors.9","is":"report","until":"2027-06-01"}],`, 1)
}

func on31December(a *coreapi.ProjectAsk) { a.Today = func() string { return "2026-12-31" } }

// TestAnUpgradeComparesByTheLevelsOfItsDay: an upgrade that moves the release
// compares the project's lines with the entries the pin's levels decide on its
// day, so a line for a rule at report is neither named as weaker nor recorded.
// Planted failure: compare is handed no day, where every level line with a
// last day has ended.
func TestAnUpgradeComparesByTheLevelsOfItsDay(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.1.0": placedText},
		spoil: mergesOwn(), files: map[string]string{ownAt: ownThree, pinFile: reportedPin()}, ask: on31December}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		comparingBound(w, rootOf(t, w))
		approvesShipped(w, u.release(t, "1.1.0"))
	}
	w := upWorld(t, u)
	out := planned(t, w, u).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("the upgrade ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
	}
	if said := weakerSaid(out.Plan); len(said) != 0 {
		t.Errorf("the plan names as weaker: %q", said)
	}
	if have, _ := w.File(rootOf(t, w), weakerFile); have != standinRow {
		t.Errorf("the record holds %q, want the tool named with no line", have)
	}
}

// TestPresetComparesByTheLevelsOfItsDay: preset compares by them too.
// Planted failure: compare is handed no day.
func TestPresetComparesByTheLevelsOfItsDay(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: mergesOwn(), ask: on31December}
	u.files = map[string]string{upLock: presetHolds(t, u, "")}
	maps.Copy(u.files, map[string]string{ownAt: ownThree, pinFile: reportedPin()})
	w, root, _, change := presetIn(t, u)
	comparingBound(w, root)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	if said := weakerSaid(out.Plan); len(said) != 0 {
		t.Errorf("the plan names as weaker: %q", said)
	}
}
