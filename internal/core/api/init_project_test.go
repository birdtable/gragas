package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// projectInitWorld is an empty project folder and a source that holds the
// release 0.9.0 with bundle, and the form that follows it at the hash the
// maintainer gives.
func projectInitWorld(t *testing.T, bundle string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	tag, _ := parentRelease(bundle)
	w := porttest.NewWorld(t)
	w.SeedSchemas("v1/document-bundle.schema.json")
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	w.Seed(releasesCache, nil)
	w.SeedRelease(bookFrom, "v0.9.0", tag)
	// the sum is read in a world of its own, as a fetch into the cache would
	// hold the release there.
	scratch := porttest.NewWorld(t)
	scratch.SeedRelease(bookFrom, "v0.9.0", tag)
	book, err := scratch.Ports().Remote.Fetch(t.Context(), bookFrom, "v0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := scratch.Ports().Remote.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	root := w.Seed("proj", map[string]string{})
	return w, root, coreapi.ProjectInit{Rulebook: "fixture-parent", Source: bookFrom, Version: "0.9.0", ContentHash: hash, Parts: []string{"base"}}
}

func newProjectInit(t *testing.T, w *porttest.World, root model.Root, f coreapi.ProjectInit, fetch bool) *coreapi.Change {
	t.Helper()
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: fetch}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	c, err := coreapi.InitProject(w.Ports(), root, f, l, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	return c
}

// TestProjectInitWritesThePinTheStateAndTheLockAndNothingElse: over a release
// the source holds, a yes writes the pin, the state file and the lock, the lock
// naming the release, the digest of its bundle and the plan that was accepted,
// and the folder holds no other file than those three.
// Planted failure: a file written outside the three, or a lock with no yes.
func TestProjectInitWritesThePinTheStateAndTheLockAndNothingElse(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, standIn(t))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing {
		t.Fatalf("outcome = %+v", out)
	}
	pin, ok := w.File(root, ".gragas/pin.yaml")
	if !ok {
		t.Fatal("no pin written")
	}
	got, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.yaml", []byte(pin))
	if err != nil || got.Rulebook != "fixture-parent" || got.Version != "0.9.0" || got.ContentHash != f.ContentHash || !slices.Equal(got.Parts, []string{"base"}) {
		t.Errorf("the pin written = %+v, %v", got, err)
	}
	lockText, _ := w.File(root, ".gragas/lock.yaml")
	lock, err := project.ParseLock(".gragas/lock.yaml", []byte(lockText))
	if err != nil {
		t.Fatalf("the lock written does not read: %v", err)
	}
	if lock.Release.Version != "0.9.0" || lock.Release.Rulebook != "fixture-parent" || lock.BundleDigest != digest.Prefix+digest.Hex([]byte(standIn(t))) {
		t.Errorf("the lock names %+v and bundle %s", lock.Release, lock.BundleDigest)
	}
	if len(lock.Yes) != 1 || lock.Yes[0].Plan != string(out.Plan.Digest) || lock.Yes[0].When != "2026-12-08" || lock.Yes[0].Command != "gragas init --kind project" {
		t.Errorf("the yes recorded = %+v, want the plan %s", lock.Yes, out.Plan.Digest)
	}
	if _, ok := w.File(root, ".gragas/state.yaml"); !ok {
		t.Error("no state file written")
	}
	for _, p := range filesOf(t, w, root) {
		if !slices.Contains([]string{".gragas/pin.yaml", ".gragas/lock.yaml", ".gragas/state.yaml"}, p) {
			t.Errorf("init wrote %s, which the plan does not name", p)
		}
	}
}

// TestProjectInitAPlanFetchesNothingAndWritesNothing: a run without --apply
// over a release the cache does not hold ends in the fetch it would make, and
// leaves the folder as it was.
func TestProjectInitAPlanFetchesNothingAndWritesNothing(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, standIn(t))
	out, _ := newProjectInit(t, w, root, f, false).Preview(t.Context())
	if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), "fetches nothing") {
		t.Errorf("preview = %+v, want it to say it fetches nothing", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a plan wrote %v", got)
	}
}

// TestProjectInitTwiceIsDoneWithNothingToDo: a second run over the files the
// first wrote ends done with nothing to change, and the lock, whose yes is the
// first run's own, is as it was. Files that are there and say something else
// are refused as already there, and nothing is changed.
// Planted failure: a second run that is refused, or that rewrites the lock.
func TestProjectInitTwiceIsDoneWithNothingToDo(t *testing.T) {
	t.Parallel()
	again := func(w *porttest.World, root model.Root, f coreapi.ProjectInit) apply.Outcome {
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
		second, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-2", "v0.0.0-test")
		if err != nil {
			t.Fatal(err)
		}
		return second.Apply(t.Context(), "")
	}
	t.Run("the same release", func(t *testing.T) {
		t.Parallel()
		w, root, f := projectInitWorld(t, standIn(t))
		newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		before, _ := w.File(root, ".gragas/lock.yaml")
		out := again(w, root, f)
		if out.Word != model.Done || !out.Nothing || len(out.Changes) != 0 {
			t.Errorf("a second init = %+v, want done with nothing to change", out)
		}
		if after, _ := w.File(root, ".gragas/lock.yaml"); after != before {
			t.Error("a second init changed the lock")
		}
	})
	t.Run("another pin", func(t *testing.T) {
		t.Parallel()
		w, root, f := projectInitWorld(t, standIn(t))
		newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		before, _ := w.File(root, ".gragas/pin.yaml")
		f.Parts = []string{"base", "forms"}
		out := again(w, root, f)
		if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), "is already there") {
			t.Errorf("a second init with another pin = %+v, want it refused as already there", out)
		}
		if after, _ := w.File(root, ".gragas/pin.yaml"); after != before {
			t.Error("a refused init changed the pin")
		}
	})
}

// TestProjectInitRefusesAReleaseAtAnotherHashAndWritesNothing: the hash given
// is not the release's, so nothing is written.
func TestProjectInitRefusesAReleaseAtAnotherHashAndWritesNothing(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, standIn(t))
	f.ContentHash = "t2:" + strings.Repeat("0", 64)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word == model.Done {
		t.Fatalf("outcome = %+v, want a refusal", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a refused release left %v", got)
	}
}

func TestProjectInitNamesTheFlagOfAFormThatIsWrong(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, standIn(t))
	for flag, edit := range map[string]func(*coreapi.ProjectInit){
		"--rulebook":     func(f *coreapi.ProjectInit) { f.Rulebook = "" },
		"--from":         func(f *coreapi.ProjectInit) { f.Source = "" },
		"--version":      func(f *coreapi.ProjectInit) { f.Version = "v1" },
		"--content-hash": func(f *coreapi.ProjectInit) { f.ContentHash = "" },
		"--parts":        func(f *coreapi.ProjectInit) { f.Parts = nil },
	} {
		g := f
		edit(&g)
		_, err := coreapi.InitProject(w.Ports(), root, g, coreapi.Lines{Command: "c", Who: "w"}, "r", "e")
		if err == nil || !strings.Contains(err.Error(), flag) {
			t.Errorf("a form wrong at %s gave %v", flag, err)
		}
	}
}

// filesOf are the files the folder holds, by path.
func filesOf(t *testing.T, w *porttest.World, root model.Root) []string {
	t.Helper()
	var out []string
	for _, dir := range []string{"", ".gragas"} {
		es, err := w.Ports().Tree.List(root, dir, model.Every)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			if !e.Dir {
				out = append(out, e.Path)
			}
		}
	}
	return out
}

// TestProjectInitRefusesASourceThatHoldsASecretAndNeverShowsIt: a source with
// a password, a query or a user in an https URL is refused as a pin file is,
// and what is said names the part and never the text.
func TestProjectInitRefusesASourceThatHoldsASecretAndNeverShowsIt(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, standIn(t))
	for _, src := range []string{"https://user:hunter2@example.com/book.git", "https://example.com/book.git?token=hunter2", "https://user@example.com/book.git"} {
		g := f
		g.Source = src
		_, err := coreapi.InitProject(w.Ports(), root, g, coreapi.Lines{Command: "c", Who: "w"}, "r", "e")
		if err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), src) {
			t.Errorf("source %q gave %v, want a refusal that does not show it", src, err)
		}
	}
}
