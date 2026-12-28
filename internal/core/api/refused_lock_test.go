package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
)

// TestALockOfAnUnreadFormReadsAndFetchesNothing: beside a lock this gragas
// does not read, a reader and fetch end on the lock's file, the source is not
// asked and no copy is filled from the installed package.
//
// Risk: a place or a fingerprint is taken from a lock that was refused.
func TestALockOfAnUnreadFormReadsAndFetchesNothing(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.install(nil)
	e.files[project.LockPath] = strings.Replace(e.files[project.LockPath], `"format":4`, `"format":99`, 1)
	e.Seed(string(e.root), e.files)
	p := e.Ports()
	source := &sourceAsked{Medium: p.Medium, of: map[string]int{}}
	p.Medium = source
	ask := coreapi.FetchAsk{State: stateFile, Today: func() string { return "2026-11-22" }, WithdrawnDays: 7}
	_, planned := coreapi.FetchPlanAt(t.Context(), p, string(e.root), pinFile, ask)
	_, fetched := coreapi.FetchAt(t.Context(), p, string(e.root), pinFile, ask)
	_, status := coreapi.StatusAt(t.Context(), p, string(e.root), pinFile, coreapi.StatusAsk{Engine: "v1.0.0",
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}, Contracts: p.Schema})
	for name, err := range map[string]error{"the plan of fetch": planned, "fetch": fetched, "status": status} {
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok || fe.Path != project.LockPath {
			t.Errorf("%s: got %v, want the lock refused", name, err)
		}
	}
	if len(source.of) != 0 {
		t.Errorf("the source was asked %v", source.of)
	}
	if len(e.Writes) != 0 {
		t.Errorf("%d files written, want none", len(e.Writes))
	}
}
