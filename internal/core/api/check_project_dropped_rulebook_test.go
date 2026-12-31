package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckSaysARulebookTheLockHoldsAndThePinLeft: a rulebook whose entry was
// taken out of the pin while the lock still holds its release is one
// upgrade-owed finding, its name masked, and a pin and a lock that agree are
// none. Putting the entry back ends it.
//
// Risk: the entry of a rulebook is deleted by hand, none of its rules is
// checked, and check passes.
func TestCheckSaysARulebookTheLockHoldsAndThePinLeft(t *testing.T) {
	t.Parallel()
	w, root, f := secondOwnsTheSetting(t)
	f.Parts = []string{"base", "std"}
	files := severalSetUp(t, w, root, f)
	whole := files[".gragas/pin.json"]
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(whole))
	if err != nil {
		t.Fatal(err)
	}
	pin.More = nil
	text, err := project.RewritePin([]byte(whole), pin)
	if err != nil {
		t.Fatal(err)
	}
	found := func(pinText, names string) []model.GateFinding {
		t.Helper()
		files[".gragas/pin.json"] = pinText
		w.Seed(string(root), files)
		w.SeedOutside("/names", names)
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", severalAsk(w))
		if err != nil {
			t.Fatal(err)
		}
		return ofKind(got, model.GateUpgradeOwed)
	}
	if got := found(whole, "zorbquux\n"); len(got) != 0 {
		t.Errorf("a pin and a lock that agree give %+v", got)
	}
	got := found(string(text), "second\n")
	if len(got) != 1 || !got[0].Fails() || got[0].File != ".gragas/lock.json" {
		t.Fatalf("a rulebook taken out of the pin gives %+v, want one finding of the lock that fails", got)
	}
	said := got[0].Entity + "\n" + got[0].Msg + "\n" + got[0].Fix
	for _, want := range []string{"the lock holds release 1.0.0", "the pin no longer names", "none of its rules was checked", "put its entry back in .gragas/pin.json"} {
		if !strings.Contains(said, want) {
			t.Errorf("the finding says %q, want %q in it", said, want)
		}
	}
	if slices.Contains(strings.Fields(strings.ReplaceAll(said, ",", " ")), "second") {
		t.Errorf("the finding shows the rulebook's listed name: %q", said)
	}
}
