package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentNotices is the notices of v that say the parent was not fetched.
func parentNotices(v model.Validation) []string {
	var out []string
	for _, n := range v.Notices {
		if strings.HasPrefix(n.Msg, "parent not fetched:") {
			out = append(out, n.Msg)
		}
	}
	return out
}

// plainNotice is the notice of a parent that was not fetched, with no why:
// the one check has always given.
const plainNotice = "parent not fetched: fixture-parent 0.9.0, so"

// TestAReadOfTheCacheAloneFetchesNothingAndReadsWhatAFetchKept: a run that
// fetches nothing, as validate and check are, says only that the parent was
// not fetched, with or without git, and fetches nothing; a read that
// fetches keeps the parent and checks the overlay against it, and the run
// that fetches nothing then reads it from the cache. Planted failure: check
// or validate fetching, or the cached parent left unread.
func TestAReadOfTheCacheAloneFetchesNothingAndReadsWhatAFetchKept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	readOnly := func(w *porttest.World) coreapi.Releases {
		return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	}
	fetching := func(w *porttest.World) coreapi.Releases {
		return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true, Again: "gragas validate"}
	}
	w, root := completed(t)
	noGit, groot := completed(t)
	noGit.RemoteMissing()
	for name, tc := range map[string]struct {
		w    *porttest.World
		root model.Root
	}{"an empty cache": {w, root}, "no git": {noGit, groot}} {
		v, err := coreapi.ValidateReleased(ctx, tc.w.Ports(), tc.root, "", readOnly(tc.w))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := parentNotices(v); len(got) != 1 || !strings.HasPrefix(got[0], plainNotice) {
			t.Errorf("%s: notices = %q, want the plain one", name, got)
		}
	}
	if cachedParent(t, w) {
		t.Fatal("a run that fetches nothing fetched the parent")
	}
	v, err := coreapi.ValidateReleased(ctx, w.Ports(), root, "", fetching(w))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentNotices(v); len(got) != 0 {
		t.Errorf("a read that fetches: notices = %q, want the parent read", got)
	}
	if !cachedParent(t, w) {
		t.Fatal("a read that fetches did not keep the parent it fetched")
	}
	v, err = coreapi.ValidateReleased(ctx, w.Ports(), root, "", readOnly(w))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentNotices(v); len(got) != 0 {
		t.Errorf("a read of the cache: notices = %q, want the parent read", got)
	}
}

// TestAReadThatFetchesNamesWhyAParentItCouldNotFetchWasLeftOut: a release whose
// content hash is not the pin's is left out with a notice naming the
// mismatch, and nothing is cached; with no git, the notice names the pin
// and that the run has none. Planted failure: a refused release read, or
// the plain notice where a fetch failed.
func TestAReadThatFetchesNamesWhyAParentItCouldNotFetchWasLeftOut(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	other, _ := parentRelease("{}\n")
	wrong, wroot := completedWith(t, other)
	noGit, groot := completed(t)
	noGit.RemoteMissing()
	for name, tc := range map[string]struct {
		w    *porttest.World
		root model.Root
		want string
	}{
		"a wrong hash": {wrong, wroot, "(refused (" + string(release.HashMismatch) + ")"},
		"no git":       {noGit, groot, "this run has none"},
	} {
		v, err := coreapi.ValidateReleased(ctx, tc.w.Ports(), tc.root, "", coreapi.Releases{Cache: releasesCache, Contracts: tc.w.Ports().Schema, Fetch: true, Again: "gragas validate"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := parentNotices(v)
		if len(got) != 1 || strings.HasPrefix(got[0], plainNotice) || !strings.Contains(got[0], tc.want) {
			t.Errorf("%s: notices = %q, want one naming %q", name, got, tc.want)
		}
	}
	if cachedParent(t, wrong) {
		t.Error("a refused parent was cached")
	}
}
