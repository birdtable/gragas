package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPinWithNoLockReadsNoRelease: over a pin of a release with no lock beside
// it, with the release fetched, each reader that reads no other record ends on
// not ready, saying to put the lock back.
//
// Risk: a pin's file is edited to any release and the lock removed, and that
// release is read as accepted. Planted: a reader that loads the project without
// the lock reads the pin's release.
func TestAPinWithNoLockReadsNoRelease(t *testing.T) {
	t.Parallel()
	releases := func(w *porttest.World) coreapi.Releases {
		return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	}
	for name, read := range map[string]func(t *testing.T, w *porttest.World) error{
		"status": func(t *testing.T, w *porttest.World) error {
			t.Helper()
			_, err := coreapi.StatusAt(t.Context(), w.Ports(), upRepo, pinFile, coreapi.StatusAsk{Engine: "v1.0.0", Releases: releases(w), Contracts: w.Ports().Schema})
			return err
		},
		"the facts": func(t *testing.T, w *porttest.World) error {
			t.Helper()
			_, _, err := coreapi.LoadFacts(t.Context(), w.Ports(), upRepo, coreapi.ProjectNames{}, nil, nil)
			return err
		},
		"the docs export": func(t *testing.T, w *porttest.World) error {
			t.Helper()
			_, err := coreapi.DocsExport(t.Context(), w.Ports(), model.DocsRequest{Here: upRepo, Pinned: true, PinFile: pinFile}, releases(w), w.Ports().Schema, nil)
			return err
		},
		"the explorer export": func(t *testing.T, w *porttest.World) error {
			t.Helper()
			_, err := coreapi.ExplorerExport(t.Context(), w.Ports(), model.ExplorerRequest{Here: upRepo, PinFile: pinFile, Pinned: true, Packaging: "standalone"}, releases(w), w.Ports().Schema, nil)
			return err
		},
		"switch": func(t *testing.T, w *porttest.World) error {
			t.Helper()
			_, r, err := coreapi.Switch(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas switch"}, coreapi.SwitchAsk{
				Start: upRepo, PinFile: pinFile, Rulebook: "globex", Source: switchTarget, Version: "0.9.0",
				Project: coreapi.ProjectAsk{Releases: releases(w)},
			})
			if r != nil {
				if r.Word() != model.NotReady {
					t.Errorf("switch ends %q, want not ready", r.Word())
				}
				return errors.New(r.Observed())
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0"}
			w := upWorld(t, u)
			fetchedInto(t, w, porttest.TreeSum(u.release(t, u.pin)))
			err := read(t, w)
			if err == nil || !strings.Contains(err.Error(), "none is read without it") || !strings.Contains(err.Error(), "put .gragas/lock.json back") {
				t.Errorf("got %v, want not ready, saying to put the lock back", err)
			}
		})
	}
}
