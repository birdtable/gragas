package project_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releaseFiles are the files of the release v1.0.0 the fetch tests seed.
func releaseFiles() map[string]string { return map[string]string{"parts.yaml": "layers: []\n"} }

// releaseSum is the sum of the release's tree as the world's Remote sums it,
// read from a world of its own so the world under test fetches nothing.
func releaseSum(t *testing.T) string {
	t.Helper()
	_, sum := fetchedRelease(t, porttest.NewWorld(t))
	return sum
}

// lockedAt is the lock of release 1.0.0 whose fingerprint is hash.
func lockedAt(hash string) *model.LockRecord {
	lock := lockOf("1.0.0")
	lock.Head().Fingerprint = hash
	return lock
}

// fetchWorld is a world with the release seeded and pinned.
func fetchWorld(t *testing.T) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedRelease(releaseFrom, "v1.0.0", releaseFiles())
	w.Seed(repoDir, git(map[string]string{pinName: lockedPin}))
	return w
}

func plan(t *testing.T, w *porttest.World, lock *model.LockRecord) (model.Fetch, error) {
	t.Helper()
	return project.FetchPlan(t.Context(), w.Ports().Tree, w.Ports().FileNames, holding(from(w.Ports(), ""), lock), repoDir, pinName)
}

func fetch(t *testing.T, w *porttest.World, lock *model.LockRecord) (model.Fetch, error) {
	t.Helper()
	return project.Fetch(t.Context(), w.Ports().Tree, w.Ports().FileNames, holding(from(w.Ports(), ""), lock), repoDir, pinName)
}

// fetchAt is FetchAt over p, the tag stating no fingerprint.
func fetchAt(t *testing.T, p port.Ports, hash string) (model.Fetch, error) {
	t.Helper()
	return project.FetchAt(t.Context(), p.Tree, p.FileNames, hashed(from(p, ""), hash), repoDir, pinName)
}

// from is what Fetch brings a release with over p, each tag stating stated.
func from(p port.Ports, stated string) project.FetchFrom {
	return project.FetchFrom{Medium: p.Medium, Remote: p.Remote,
		Stated: func(model.TagInfo, string, string) (string, error) { return stated, nil }}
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
	w := fetchWorld(t)
	lock := lockedAt(sum)
	got, err := plan(t, w, lock)
	if err != nil || got.State != model.FetchMissing {
		t.Fatalf("FetchPlan = %+v, %v, want the state %q", got, err, model.FetchMissing)
	}
	if cachedCopy(t, w) != "" {
		t.Fatal("a dry run fetched the release")
	}
	got, err = fetch(t, w, lock)
	if err != nil || got.State != model.FetchPlaced || got.Sum != sum || got.Again {
		t.Fatalf("Fetch = %+v, %v, want it placed with the sum %s", got, err, sum)
	}
	if got.Pin != pinName || got.Version != "1.0.0" || got.Source != releaseFrom || got.ContentHash != sum {
		t.Errorf("Fetch = %+v, want the pin's path, version and source and the lock's hash", got)
	}
	if _, err := loadLocked(t, w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName); err != nil {
		t.Errorf("Load after Fetch = %v", err)
	}
	for name, run := range map[string]func(*testing.T, *porttest.World, *model.LockRecord) (model.Fetch, error){"Fetch": fetch, "FetchPlan": plan} {
		got, err = run(t, w, lock)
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
	w := fetchWorld(t)
	lock := lockedAt(sum)
	if _, err := fetch(t, w, lock); err != nil {
		t.Fatal(err)
	}
	book := cachedCopy(t, w)
	w.Seed(string(book), map[string]string{"parts.yaml": "layers: [x]\n"})
	got, err := plan(t, w, lock)
	if err != nil || got.State != model.FetchChanged || got.Sum == sum || got.Sum == "" {
		t.Fatalf("FetchPlan = %+v, %v, want the state %q with the planted copy's sum", got, err, model.FetchChanged)
	}
	if c, _ := w.File(book, "parts.yaml"); c != "layers: [x]\n" {
		t.Fatalf("a dry run changed the copy: parts.yaml is %q", c)
	}
	got, err = fetch(t, w, lock)
	if err != nil || got.State != model.FetchPlaced || !got.Again || got.Sum != sum {
		t.Fatalf("Fetch = %+v, %v, want it placed again with the sum %s", got, err, sum)
	}
	if c, _ := w.File(cachedCopy(t, w), "parts.yaml"); c != releaseFiles()["parts.yaml"] {
		t.Errorf("after Fetch parts.yaml is %q, want the release's", c)
	}
	if _, err := loadLocked(t, w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName); err != nil {
		t.Errorf("Load after Fetch = %v", err)
	}
}

// TestFetchRefusesAReleaseWhoseHashIsNotTheLocks: a release fetched afresh
// whose tree has another hash than the lock's fingerprint is refused at the
// pin, naming both, and the copy is not kept.
func TestFetchRefusesAReleaseWhoseHashIsNotTheLocks(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	other := "t2:" + strings.Repeat("a", 64)
	w := fetchWorld(t)
	_, err := fetch(t, w, lockedAt(other))
	hr, ok := errors.AsType[*project.HashRefused](err)
	if !ok {
		t.Fatalf("Fetch = %v, want a *project.HashRefused", err)
	}
	if hr.Word() != model.Refused {
		t.Errorf("Word() = %q, want %q", hr.Word(), model.Refused)
	}
	for _, s := range []string{pinName + ":1:", "content hash " + sum, "it is held to " + other} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("Fetch = %q, want it to name %q", err, s)
		}
	}
	if cachedCopy(t, w) != "" {
		t.Error("the refused copy was kept in the releases cache")
	}
}

// TestFetchWithNoHashSaysItAndKeepsNothing: with no lock, fetch of the pin is
// not ready; held to no hash, the release is fetched, summed and removed, and
// the sum is answered.
func TestFetchWithNoHashSaysItAndKeepsNothing(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := fetchWorld(t)
	_, err := fetch(t, w, nil)
	notReady(t, err, "release 1.0.0", ".gragas/lock.json")
	_, err = plan(t, w, nil)
	notReady(t, err, "release 1.0.0", ".gragas/lock.json")
	got, err := fetchAt(t, w.Ports(), "")
	if err != nil || got.State != model.FetchFirst || got.Sum != sum {
		t.Fatalf("FetchAt = %+v, %v, want the state %q with the sum %s", got, err, model.FetchFirst, sum)
	}
	if cachedCopy(t, w) != "" {
		t.Error("the copy nothing vouched for was kept in the releases cache")
	}
	if c, _ := w.File(repoDir, pinName); c != lockedPin {
		t.Errorf("FetchAt wrote the pin: %q", c)
	}
}

// TestAReleaseIsHeldToWhatItsTagStates: a release whose tag
// states another fingerprint than its files have is refused at the pin's line,
// naming both, and so is one whose tag cannot be read, and one fetched with no
// reader of its tag; none answers a hash to write, and no copy is kept. The
// same release with the fingerprint its files have answers the hash. A hash
// given does not stand in for what the tag states.
func TestAReleaseIsHeldToWhatItsTagStates(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	other := "t2:" + strings.Repeat("a", 64)
	run := func(t *testing.T, hash string, stated project.Stated) (model.Fetch, *porttest.World, error) {
		t.Helper()
		w := fetchWorld(t)
		with := from(w.Ports(), "")
		with.Stated = stated
		got, err := project.FetchAt(t.Context(), w.Ports().Tree, w.Ports().FileNames, hashed(with, hash), repoDir, pinName)
		return got, w, err
	}
	states := func(hash string, err error) project.Stated {
		return func(_ model.TagInfo, rulebook, version string) (string, error) {
			if rulebook != "rulebook" || version != "1.0.0" {
				return "", fmt.Errorf("asked of release %s of %s, want the pin's", version, rulebook)
			}
			return hash, err
		}
	}
	for name, c := range map[string]struct {
		stated project.Stated
		says   []string
	}{
		"another fingerprint": {states(other, nil), []string{pinName + ":1:", "content hash " + sum, "states the fingerprint " + other}},
		"one not read":        {states("", errors.New("stated twice")), []string{pinName + ":1:", "content hash " + sum, "stated twice"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, w, err := run(t, "", c.stated)
			refused, ok := errors.AsType[*project.TagRefused](err)
			if !ok {
				t.Fatalf("Fetch = %+v, %v, want a *project.TagRefused", got, err)
			}
			if refused.Word() != model.Refused || strings.Contains(refused.Hint(), project.FetchLine) {
				t.Errorf("Word() = %q, Hint() = %q, want %q and no line that fetches again", refused.Word(), refused.Hint(), model.Refused)
			}
			for _, s := range c.says {
				if !strings.Contains(refused.Observed(), s) {
					t.Errorf("Observed() = %q, want it to name %q", refused.Observed(), s)
				}
			}
			if got.Sum != "" || got.State == model.FetchFirst {
				t.Errorf("Fetch = %+v, want no hash to write", got)
			}
			if cachedCopy(t, w) != "" {
				t.Error("the refused copy was kept in the releases cache")
			}
		})
	}
	t.Run("no reader", func(t *testing.T) {
		t.Parallel()
		got, w, err := run(t, "", nil)
		if err == nil || got.Sum != "" || cachedCopy(t, w) != "" {
			t.Errorf("Fetch = %+v, %v, want an error, no hash and no copy", got, err)
		}
	})
	t.Run("the fingerprint of its files", func(t *testing.T) {
		t.Parallel()
		got, w, err := run(t, "", states(sum, nil))
		if err != nil || got.State != model.FetchFirst || got.Sum != sum || got.HeldTo != model.FetchHeldToTag || cachedCopy(t, w) != "" {
			t.Errorf("Fetch = %+v, %v, want the state %q with the sum %s held to the tag and no copy", got, err, model.FetchFirst, sum)
		}
	})
	t.Run("no fingerprint", func(t *testing.T) {
		t.Parallel()
		got, _, err := run(t, "", states("", nil))
		if err != nil || got.Sum != sum || got.HeldTo != model.FetchHeldToNothing {
			t.Errorf("Fetch = %+v, %v, want the sum %s held to nothing", got, err, sum)
		}
	})
	t.Run("a hash given", func(t *testing.T) {
		t.Parallel()
		got, w, err := run(t, sum, states(other, nil))
		if _, ok := errors.AsType[*project.TagRefused](err); !ok || cachedCopy(t, w) != "" {
			t.Errorf("FetchAt = %+v, %v, want a *project.TagRefused and no copy", got, err)
		}
	})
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
			return project.FetchPlan(t.Context(), p.Tree, p.FileNames, from(p, ""), repoDir, pinName)
		},
		"Fetch": func() (model.Fetch, error) {
			return project.Fetch(t.Context(), p.Tree, p.FileNames, from(p, ""), repoDir, pinName)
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
// both runs, and a fetch held to no hash is too.
func TestFetchWithNoGitIsNotReady(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{pinName: lockedPin}))
	w.RemoteMissing()
	p := w.Ports()
	_, err := project.FetchPlan(t.Context(), p.Tree, p.FileNames, holding(from(p, ""), lockedAt(noTree)), repoDir, pinName)
	notReady(t, err, pinName+":1:", "programs.git", "GRAGAS_GIT")
	noPath(t, err)
	_, err = project.Fetch(t.Context(), p.Tree, p.FileNames, holding(from(p, ""), lockedAt(noTree)), repoDir, pinName)
	notReady(t, err, pinName+":1:", "programs.git", "GRAGAS_GIT")
	noPath(t, err)
	_, err = fetchAt(t, p, "")
	notReady(t, err, pinName+":1:", "programs.git", "GRAGAS_GIT")
	noPath(t, err)
}

// holding is from holding the fetch to lock, and hashed to hash.
func holding(from project.FetchFrom, lock *model.LockRecord) project.FetchFrom {
	from.Lock = lock
	return from
}

func hashed(from project.FetchFrom, hash string) project.FetchFrom {
	from.Hash = hash
	return from
}
