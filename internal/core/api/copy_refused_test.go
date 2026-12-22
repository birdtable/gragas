package coreapi_test

import (
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// plantedIn adds a file to the cached copy of release version of from in w,
// so the copy has another content hash than the release.
func plantedIn(t *testing.T, w *porttest.World, from, version string) {
	t.Helper()
	book, err := cachedRoot(t.Context(), w.Ports().Medium, from, "v"+version)
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(book), map[string]string{"planted.yaml": "x: 1\n"})
}

// TestACopyThatChangedIsRefusedAndTheWayOnMendsIt: waive, baseline, preset
// and its check end refused over a cached copy that is not the one the pin
// holds, or, where the pin was bumped past the lock, the lock. What the
// refusal says to run puts the release in the copy's place, and the command
// does not end on the copy again.
// Planted failure: the copy taken for a project that is not ready, or the
// lock's release said to be mended by a fetch, which reads the pin's alone.
func TestACopyThatChangedIsRefusedAndTheWayOnMendsIt(t *testing.T) {
	t.Parallel()
	for how, c := range map[string]struct {
		world func(t *testing.T) (upProject, *porttest.World)
		next  string
		mend  func(t *testing.T, w *porttest.World, u upProject) error
	}{
		"the pin's": {
			world: func(t *testing.T) (upProject, *porttest.World) {
				t.Helper()
				u, sum := parted(t)
				w := upWorld(t, u)
				fetchedInto(t, w, sum)
				return u, w
			},
			next: "run gragas fetch --apply, or " + holdThePin,
			mend: func(t *testing.T, w *porttest.World, _ upProject) error {
				t.Helper()
				_, err := coreapi.FetchAt(t.Context(), w.Ports(), upRepo, pinFile, coreapi.FetchAsk{})
				return err
			},
		},
		"the lock's": {
			world: func(t *testing.T) (upProject, *porttest.World) {
				t.Helper()
				u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.2.0", lock: "1.0.0"}
				w := upWorld(t, u)
				for _, v := range u.lists {
					if _, err := releasedRoot(t.Context(), w.Ports().Medium, upFrom, "v"+v); err != nil {
						t.Fatal(err)
					}
				}
				return u, w
			},
			next: "run gragas upgrade",
			mend: func(t *testing.T, w *porttest.World, u upProject) error {
				t.Helper()
				_, r, err := upgradeIn(t, w, u)
				if r != nil {
					t.Errorf("upgrade ends %q on %q", r.Word(), r.Observed())
				}
				return err
			},
		},
	} {
		for name, ends := range firstReads() {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				u, w := c.world(t)
				plantedIn(t, w, upFrom, "1.0.0")
				r, err := ends(t, w.Ports(), u.asked(w))
				if err != nil || r == nil {
					t.Fatalf("got %+v, %v; want a refusal", r, err)
				}
				if r.Word() != model.Refused || !strings.Contains(r.Observed(), "the cached release 1.0.0 of fixture-parent") || !strings.HasPrefix(r.Hint(), c.next) {
					t.Errorf("ends %q on %q, next %q; want refused, then %q", r.Word(), r.Observed(), r.Hint(), c.next)
				}
				if err := c.mend(t, w, u); err != nil {
					t.Fatalf("the way on: %v", err)
				}
				if r, err = ends(t, w.Ports(), u.asked(w)); r != nil && r.Word() == model.Refused || err != nil && strings.Contains(err.Error(), "the cached release") {
					t.Errorf("after the way on: %+v, %v; want the copy read", r, err)
				}
			})
		}
	}
}

// TestACopyThatChangesBeforeThePlanIsRefused: a cached copy that changes once
// waive, baseline or preset has read it ends the run over a refused release,
// with the way on, and writes no file.
// Planted failure: such a run taken for one that failed.
func TestACopyThatChangesBeforeThePlanIsRefused(t *testing.T) {
	t.Parallel()
	ledger := func(ask func(*testing.T, port.Ports, coreapi.ProjectAsk) (*coreapi.Change, *model.Refusal, error)) func(t *testing.T) (*porttest.World, *coreapi.Change, *model.Refusal, error) {
		return func(t *testing.T) (*porttest.World, *coreapi.Change, *model.Refusal, error) {
			t.Helper()
			u, sum := parted(t)
			w := upWorld(t, u)
			fetchedInto(t, w, sum)
			ch, r, err := ask(t, w.Ports(), u.asked(w))
			return w, ch, r, err
		}
	}
	for name, change := range map[string]func(t *testing.T) (*porttest.World, *coreapi.Change, *model.Refusal, error){
		"waive":    ledger(waiving),
		"baseline": ledger(counting),
		"preset": func(t *testing.T) (*porttest.World, *coreapi.Change, *model.Refusal, error) {
			t.Helper()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			u.files = map[string]string{upLock: presetHolds(t, u, "")}
			w := upWorld(t, u)
			fetchedInto(t, w, porttest.TreeSum(u.release(t, u.pin)))
			ch, r, err := coreapi.PresetProject(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-1"}, upRepo, pinFile, u.asked(w))
			return w, ch, r, err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ch, r, err := change(t)
			if r != nil || err != nil {
				t.Fatalf("got %+v, %v; want a change", r, err)
			}
			plantedIn(t, w, upFrom, "1.0.0")
			out := ch.Apply(t.Context(), "")
			next, refused := coreapi.OverARefusedRelease(out)
			if want := "run gragas fetch --apply, or " + holdThePin; !refused || !strings.HasPrefix(next, want) || len(out.Changes) != 0 {
				t.Errorf("a release refused %v, next %q (%+v); want true, %q", refused, next, out, want)
			}
		})
	}
}

// TestASwitchOverACopyThatChangedIsRefused: a switch ends refused over a
// cached copy of the pin's release that changed, at its first read and where
// it changes before the plan, with one way on for both; once that is run, the
// switch is planned.
// Planted failure: the first read taken for a project that is not ready.
func TestASwitchOverACopyThatChangedIsRefused(t *testing.T) {
	t.Parallel()
	const next = "run gragas fetch --apply, or " + holdThePin
	asked := func(t *testing.T) (*porttest.World, func() (*coreapi.Change, *model.Refusal, error)) {
		t.Helper()
		w, _, toHash := switchWorld(t, "fixture-parent", "globex", true)
		w.Instant(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
		return w, func() (*coreapi.Change, *model.Refusal, error) {
			return coreapi.Switch(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas switch", Applies: "gragas switch --apply", Run: "run-1"}, coreapi.SwitchAsk{
				Start: switchRepo, PinFile: pinFile, Rulebook: "globex", Source: switchTarget, Version: "0.9.0", ContentHash: toHash,
				Project: coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}})
		}
	}
	t.Run("at the first read", func(t *testing.T) {
		t.Parallel()
		w, ask := asked(t)
		plantedIn(t, w, switchFrom, "0.9.0")
		_, r, err := ask()
		if err != nil || r == nil {
			t.Fatalf("got %+v, %v; want a refusal", r, err)
		}
		if r.Word() != model.Refused || !strings.Contains(r.Observed(), "the cached release 0.9.0 of fixture-parent") || !strings.HasPrefix(r.Hint(), next) {
			t.Errorf("ends %q on %q, next %q; want refused, then %q", r.Word(), r.Observed(), r.Hint(), next)
		}
		if _, err := coreapi.FetchAt(t.Context(), w.Ports(), switchRepo, pinFile, coreapi.FetchAsk{}); err != nil {
			t.Fatalf("the way on: %v", err)
		}
		if ch, r, err := ask(); ch == nil || r != nil || err != nil {
			t.Errorf("after the way on: %+v, %v; want a change", r, err)
		}
	})
	t.Run("before the plan", func(t *testing.T) {
		t.Parallel()
		w, ask := asked(t)
		ch, r, err := ask()
		if r != nil || err != nil {
			t.Fatalf("got %+v, %v; want a change", r, err)
		}
		plantedIn(t, w, switchFrom, "0.9.0")
		ch.Confirm("globex")
		out := ch.Apply(t.Context(), "")
		if way, refused := coreapi.OverARefusedRelease(out); !refused || !strings.HasPrefix(way, next) || len(out.Changes) != 0 {
			t.Errorf("a release refused %v, next %q (%+v); want true, %q", refused, way, out, next)
		}
	})
}
