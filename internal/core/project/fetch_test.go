package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releaseFiles are the files of the release v1.0.0 the fetch tests seed.
func releaseFiles() map[string]string { return map[string]string{"parts.yaml": "layers: []\n"} }

// firstPin pins the release v1.0.0 by its version alone, with no content
// hash: a first pin, which fetch reads and Load refuses.
const firstPin = `{"format":1,"rulebook":"rulebook","source":"` + releaseFrom + `","tags":["part:base"],"version":"1.0.0"}` + "\n"

// releaseSum is the sum of the release's tree as the world's Remote sums it,
// read from a world of its own so the world under test fetches nothing.
func releaseSum(t *testing.T) string {
	t.Helper()
	_, sum := fetchedRelease(t, porttest.NewWorld(t))
	return sum
}

// fetchWorld is a world with the release seeded and the pin pin.
func fetchWorld(t *testing.T, pin string) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedRelease(releaseFrom, "v1.0.0", releaseFiles())
	w.Seed(repoDir, git(map[string]string{pinName: pin}))
	return w
}

func plan(t *testing.T, w *porttest.World) (model.Fetch, error) {
	t.Helper()
	return project.FetchPlan(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
}

func fetch(t *testing.T, w *porttest.World) (model.Fetch, error) {
	t.Helper()
	return project.Fetch(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
}

// cachedCopy is the world's copy of the release, "" when it holds none.
func cachedCopy(t *testing.T, w *porttest.World) model.Root {
	t.Helper()
	book, err := cachedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.0.0")
	if errors.Is(err, port.ErrNotFetched) {
		return ""
	} else if err != nil {
		t.Fatal(err)
	}
	return book
}

// TestFetchPlacesTheReleaseOnceAndThenHasNothingToDo: a dry run of a release
// not fetched says it would fetch it and fetches nothing; fetch places it,
// and Load then reads it; a second fetch, and a dry run, find it held.
func TestFetchPlacesTheReleaseOnceAndThenHasNothingToDo(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := fetchWorld(t, pinOfRelease(sum))
	got, err := plan(t, w)
	if err != nil || got.State != model.FetchMissing {
		t.Fatalf("FetchPlan = %+v, %v, want the state %q", got, err, model.FetchMissing)
	}
	if cachedCopy(t, w) != "" {
		t.Fatal("a dry run fetched the release")
	}
	got, err = fetch(t, w)
	if err != nil || got.State != model.FetchPlaced || got.Sum != sum || got.Again {
		t.Fatalf("Fetch = %+v, %v, want it placed with the sum %s", got, err, sum)
	}
	if got.Pin != pinName || got.Version != "1.0.0" || got.Source != releaseFrom || got.ContentHash != sum {
		t.Errorf("Fetch = %+v, want the pin's path, version, source and hash", got)
	}
	if _, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName); err != nil {
		t.Errorf("Load after Fetch = %v", err)
	}
	for name, run := range map[string]func(*testing.T, *porttest.World) (model.Fetch, error){"Fetch": fetch, "FetchPlan": plan} {
		got, err = run(t, w)
		if err != nil || got.State != model.FetchHeld {
			t.Errorf("a second %s = %+v, %v, want the state %q", name, got, err, model.FetchHeld)
		}
	}
}

// TestFetchReplacesACopyChangedOnTheDisk: a byte planted in the cached copy
// is a changed copy to a dry run, which removes nothing; fetch removes it,
// fetches the release afresh, and Load reads it again.
func TestFetchReplacesACopyChangedOnTheDisk(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := fetchWorld(t, pinOfRelease(sum))
	if _, err := fetch(t, w); err != nil {
		t.Fatal(err)
	}
	book := cachedCopy(t, w)
	w.Seed(string(book), map[string]string{"parts.yaml": "layers: [x]\n"})
	got, err := plan(t, w)
	if err != nil || got.State != model.FetchChanged || got.Sum == sum || got.Sum == "" {
		t.Fatalf("FetchPlan = %+v, %v, want the state %q with the planted copy's sum", got, err, model.FetchChanged)
	}
	if c, _ := w.File(book, "parts.yaml"); c != "layers: [x]\n" {
		t.Fatalf("a dry run changed the copy: parts.yaml is %q", c)
	}
	got, err = fetch(t, w)
	if err != nil || got.State != model.FetchPlaced || !got.Again || got.Sum != sum {
		t.Fatalf("Fetch = %+v, %v, want it placed again with the sum %s", got, err, sum)
	}
	if c, _ := w.File(cachedCopy(t, w), "parts.yaml"); c != releaseFiles()["parts.yaml"] {
		t.Errorf("after Fetch parts.yaml is %q, want the release's", c)
	}
	if _, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName); err != nil {
		t.Errorf("Load after Fetch = %v", err)
	}
}

// TestFetchRefusesAReleaseWhoseHashIsNotThePins: a release fetched afresh
// whose tree has another hash than the pin's is refused at the content_hash
// line, naming both, and the copy is not kept.
func TestFetchRefusesAReleaseWhoseHashIsNotThePins(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	other := "t2:" + strings.Repeat("a", 64)
	w := fetchWorld(t, pinOfRelease(other))
	_, err := fetch(t, w)
	hr, ok := errors.AsType[*project.HashRefused](err)
	if !ok {
		t.Fatalf("Fetch = %v, want a *project.HashRefused", err)
	}
	if hr.Word() != model.Refused {
		t.Errorf("Word() = %q, want %q", hr.Word(), model.Refused)
	}
	for _, s := range []string{pinName + ":1:", "content hash " + sum, "content_hash is " + other} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("Fetch = %q, want it to name %q", err, s)
		}
	}
	if cachedCopy(t, w) != "" {
		t.Error("the refused copy was kept in the releases cache")
	}
}

// TestFetchOfAFirstPinSaysTheHashAndKeepsNothing: a pin with a version and
// no content_hash, which Load refuses, is read by fetch: a dry run fetches
// nothing, and fetch answers the release's sum and keeps no copy.
func TestFetchOfAFirstPinSaysTheHashAndKeepsNothing(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := fetchWorld(t, firstPin)
	if _, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName); err == nil {
		t.Fatal("Load read a pin with no content_hash")
	}
	got, err := plan(t, w)
	if err != nil || got.State != model.FetchFirst || got.Sum != "" {
		t.Fatalf("FetchPlan = %+v, %v, want the state %q and no sum", got, err, model.FetchFirst)
	}
	got, err = fetch(t, w)
	if err != nil || got.State != model.FetchFirst || got.Sum != sum {
		t.Fatalf("Fetch = %+v, %v, want the state %q with the sum %s", got, err, model.FetchFirst, sum)
	}
	if cachedCopy(t, w) != "" {
		t.Error("a first pin's copy was kept in the releases cache")
	}
	if c, _ := w.File(repoDir, pinName); c != firstPin {
		t.Errorf("Fetch wrote the pin: %q", c)
	}
}

// TestFetchOfAFolderHasNothingToFetch: a pin of a folder of the repository
// names no release, and neither run reaches the Remote, which answers
// ErrUnavailable to any call.
func TestFetchOfAFolderHasNothingToFetch(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{pinName: cleanPin}))
	w.RemoteMissing()
	p := w.Ports()
	for name, run := range map[string]func() (model.Fetch, error){
		"FetchPlan": func() (model.Fetch, error) {
			return project.FetchPlan(t.Context(), p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
		},
		"Fetch": func() (model.Fetch, error) {
			return project.Fetch(t.Context(), p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
		},
	} {
		got, err := run()
		if err != nil || got.State != model.FetchFolder || got.Rulebook != "fixture-base" {
			t.Errorf("%s = %+v, %v, want the state %q", name, got, err, model.FetchFolder)
		}
	}
}

// noPath fails when err names PATH: gragas looks up no program there, so a
// line that says how to name git never sends a person to it.
func noPath(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), "PATH") {
		t.Errorf("%q names PATH, where gragas looks up no program", err)
	}
}

// TestFetchWithNoGitIsNotReady: with a Remote that answers ErrUnavailable,
// a release is not ready, naming programs.git and GRAGAS_GIT and not PATH, in
// both runs, and a first pin's fetch is too.
func TestFetchWithNoGitIsNotReady(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{pinName: pinOfRelease("t2:" + strings.Repeat("0", 64))}))
	w.RemoteMissing()
	p := w.Ports()
	_, err := project.FetchPlan(t.Context(), p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
	notReady(t, err, pinName+":1:", "programs.git", "GRAGAS_GIT")
	noPath(t, err)
	_, err = project.Fetch(t.Context(), p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
	notReady(t, err, pinName+":1:", "programs.git", "GRAGAS_GIT")
	noPath(t, err)
	w.Seed(repoDir, git(map[string]string{pinName: firstPin}))
	_, err = project.Fetch(t.Context(), p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
	notReady(t, err, pinName+":1:", "programs.git", "GRAGAS_GIT")
	noPath(t, err)
}
