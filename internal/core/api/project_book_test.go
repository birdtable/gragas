package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentless is the fixture bundle without its parent and imports, which a
// status of the release would have to fetch.
func parentless(d *mc.BundleDocument) {
	d.Identity.Extends = nil
	for i := range d.Rules {
		if d.Rules[i].Origin == mc.OriginImported {
			d.Rules[i].Origin = mc.OriginAuthored
		}
	}
}

// TestABrokenBundleIsRefusedAndTheSourceIsNotRead: a held release whose
// bundle.json is not a bundle, or is not a plain file, is refused naming it.
// Risk: a project judged by source files the release's maker did not release.
func TestABrokenBundleIsRefusedAndTheSourceIsNotRead(t *testing.T) {
	t.Parallel()
	refused := func(t *testing.T, w *porttest.World, l project.Loaded, ask coreapi.ProjectAsk) {
		t.Helper()
		_, err := coreapi.ProjectBook(t.Context(), w.Ports(), l, ask)
		if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), coreapi.BundlePath) && !strings.Contains(err.Error(), "bundle of the release") {
			t.Errorf("projectBook = %v, want not ready naming the bundle", err)
		}
	}
	t.Run("not a bundle", func(t *testing.T) {
		t.Parallel()
		w, l, ask := releasePin(t, parentless, map[string]string{coreapi.BundlePath: `{"contract":"2.2"}` + "\n"})
		refused(t, w, l, ask)
	})
	t.Run("not a plain file", func(t *testing.T) {
		t.Parallel()
		w, l, ask := releasePin(t, parentless, nil)
		l.Rulebook = w.Seed("/held", map[string]string{coreapi.BundlePath + "/x": "a file below it\n"})
		refused(t, w, l, ask)
	})
}

// TestAReleasesProofsAreReadOnlyAsItsListNamesThem: the proof grid of a held
// release is read when the release lists it, is said to be absent when the
// release holds none, and is refused when it is there and not listed.
// Risk: a standing read from proofs the release does not carry.
func TestAReleasesProofsAreReadOnlyAsItsListNamesThem(t *testing.T) {
	t.Parallel()
	decode := func([]byte) (model.ProofGrid, error) { return model.ProofGrid{}, nil }

	grid := func(t *testing.T, more map[string]string) (*porttest.World, release.Fetched) {
		t.Helper()
		w, l, ask := releasePin(t, parentless, more)
		got, err := coreapi.HeldRelease(t.Context(), w.Ports(), l, ask)
		if err != nil {
			t.Fatalf("HeldRelease: %v", err)
		}
		return w, got
	}
	w, got := grid(t, map[string]string{coreapi.FolderProof: "{}\n"})
	if _, proofs, err := coreapi.ReleaseGrid(w.Ports().Tree, got, decode); err != nil || !proofs {
		t.Errorf("a listed grid: proofs %v, %v, want it read", proofs, err)
	}
	got.Root = w.Seed("/changed", map[string]string{coreapi.FolderProof: "{ }\n"})
	if _, _, err := coreapi.ReleaseGrid(w.Ports().Tree, got, decode); !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("a grid that is not the listed file: %v, want not ready", err)
	}
	w, got = grid(t, nil)
	if _, proofs, err := coreapi.ReleaseGrid(w.Ports().Tree, got, decode); err != nil || proofs {
		t.Errorf("no grid: proofs %v, %v, want none and no error", proofs, err)
	}
	got.Root = w.Seed("/added", map[string]string{coreapi.FolderProof: "{}\n"})
	_, _, err := coreapi.ReleaseGrid(w.Ports().Tree, got, decode)
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), coreapi.FolderProof) {
		t.Errorf("a grid the list does not name: %v, want not ready naming %s", err, coreapi.FolderProof)
	}
}
