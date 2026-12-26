package project_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const packageAt = "node_modules/@example/rulebook"

// packageAsks is what a run asked of the installed package's side: the entries
// a medium was made for, and how often a release was fetched.
type packageAsks struct {
	entries  []model.ProjectRelease
	released int
}

// packageMedium is the world's medium for the entry at: Held answers the
// fetched copy, then the filled one, and fills one from files where at names a
// place.
type packageMedium struct {
	port.Medium
	at    model.ProjectRelease
	files map[string]string
	asks  *packageAsks
}

func (m packageMedium) Held(ctx context.Context, from, version string) (model.Placed, error) {
	got, err := m.Medium.Held(ctx, from, version)
	if !errors.Is(err, port.ErrNotFetched) || m.at.Fingerprint == "" {
		return got, err
	}
	root, err := m.Filled(ctx, m.at.Fingerprint)
	if errors.Is(err, port.ErrNotFetched) && m.at.Package != "" {
		root, err = m.Fill(ctx, m.at.Fingerprint, func(put func(string, []byte) error) error {
			for name, text := range m.files {
				if err := put(name, []byte(text)); err != nil {
					return err
				}
			}
			return nil
		})
	}
	if err != nil {
		return model.Placed{}, err
	}
	return model.Placed{Root: root, Filled: true}, nil
}

func (m packageMedium) Release(ctx context.Context, from, version string) (model.Placed, error) {
	m.asks.released++
	return m.Medium.Release(ctx, from, version)
}

// packageReaders reads a project's release in w with files as its package.
func packageReaders(w *porttest.World, files map[string]string) (port.Readers, *packageAsks) {
	p, asks := w.Ports(), &packageAsks{}
	return port.Readers{Medium: packageMedium{Medium: p.Medium, asks: asks}, Remote: p.Remote, For: func(at model.ProjectRelease) port.Medium {
		asks.entries = append(asks.entries, at)
		return packageMedium{Medium: p.Medium, at: at, files: files, asks: asks}
	}}, asks
}

// lockNaming is the lock of the release fetchWorld seeds, held to sum, whose
// package is at packageAt.
func lockNaming(t *testing.T, sum string) string {
	t.Helper()
	l := aLock()
	l.Release, l.Version, l.Fingerprint, l.Package = "rulebook", "1.0.0", sum, packageAt
	data, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// packageWorld is a repository with pin and lock whose release is there to
// fetch and not fetched.
func packageWorld(t *testing.T, pin, lock string) *porttest.World {
	t.Helper()
	w := fetchWorld(t, pin)
	w.Seed(repoDir, git(map[string]string{pinName: pin, project.LockPath: lock}))
	return w
}

// fetchFrom is Fetch in w through rd.
func fetchFrom(t *testing.T, w *porttest.World, rd port.Readers) (model.Fetch, error) {
	t.Helper()
	f := from(w.Ports(), "")
	f.Readers = rd
	return project.Fetch(t.Context(), w.Ports().Tree, w.Ports().FileNames, f, repoDir, pinName)
}

// TestTheRulebooksOfAProjectAreWhatItRecorded: a pin of a release is one entry
// with the pin's own fingerprint, whose place is the lock's word for the same
// rulebook alone; a pin of a folder has none.
//
// Risk: a lock of another rulebook says where this one's rules are read.
func TestTheRulebooksOfAProjectAreWhatItRecorded(t *testing.T) {
	t.Parallel()
	pin := model.Pin{Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0", ContentHash: "t2:1"}
	bare := model.ProjectRelease{Root: repoDir, Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0", Fingerprint: "t2:1"}
	placed := bare
	placed.Package = packageAt
	for name, c := range map[string]struct {
		pin  model.Pin
		lock *model.LockRecord
		want []model.ProjectRelease
	}{
		"a folder's pin":             {pin: model.Pin{Rulebook: "rulebook", Source: "book"}, lock: &model.LockRecord{Release: "rulebook", Package: packageAt}},
		"no lock":                    {pin: pin, want: []model.ProjectRelease{bare}},
		"a lock with the place":      {pin: pin, lock: &model.LockRecord{Release: "rulebook", Fingerprint: "t2:2", Package: packageAt}, want: []model.ProjectRelease{placed}},
		"a lock of another rulebook": {pin: pin, lock: &model.LockRecord{Release: "other", Package: packageAt}, want: []model.ProjectRelease{bare}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := project.Rulebooks(repoDir, c.pin, c.lock); !slices.Equal(got, c.want) {
				t.Errorf("Rulebooks = %+v; want %+v", got, c.want)
			}
		})
	}
}

// TestALoadReadsThePackageAndAFetchDoesNot: with the place in the lock and
// nothing fetched, a load by readers that look further reads the copy the
// package filled, held to the pin's fingerprint, and fetches nothing. A dry run
// by the same readers then says that the release is missing, and a fetch asks
// the source for it, once; neither looks at the package or its copy.
//
// Risk: a package no source has is held for the fetched release. Planted: Fetch
// reading through rd.For holds the package's copy.
func TestALoadReadsThePackageAndAFetchDoesNot(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := packageWorld(t, pinOfRelease(sum), lockNaming(t, sum))
	rd, asks := packageReaders(w, releaseFiles())
	tree, names := w.Ports().Tree, w.Ports().FileNames
	loaded, err := project.Load(t.Context(), tree, names, rd, repoDir, pinName)
	if err != nil || !loaded.Unasked || !strings.HasSuffix(string(loaded.Rulebook), strings.TrimPrefix(sum, "t2:")) {
		t.Fatalf("Load reads %s, unasked %t, %v; want the filled copy, named by its hash", loaded.Rulebook, loaded.Unasked, err)
	}
	want := model.ProjectRelease{Root: repoDir, Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0", Fingerprint: sum, Package: packageAt}
	if len(asks.entries) == 0 || slices.ContainsFunc(asks.entries, func(at model.ProjectRelease) bool { return at != want }) || asks.released != 0 {
		t.Errorf("Load looked for %+v and fetched %d times; want %+v and none", asks.entries, asks.released, want)
	}
	asks.entries = nil
	if got, err := project.FetchPlan(t.Context(), tree, names, rd, repoDir, pinName); err != nil || got.State != model.FetchMissing || asks.released != 0 {
		t.Errorf("FetchPlan = %+v, %v after %d fetches; want the release missing and none", got, err, asks.released)
	}
	if got, err := fetchFrom(t, w, rd); err != nil || got.State != model.FetchPlaced || got.Sum != sum || asks.released != 1 {
		t.Errorf("Fetch = %+v, %v after %d fetches; want the release placed from its source, once", got, err, asks.released)
	}
	if len(asks.entries) != 0 {
		t.Errorf("a fetch looked for the package of %+v", asks.entries)
	}
	if got, err := project.Load(t.Context(), tree, names, rd, repoDir, pinName); err != nil || got.Unasked || got.Rulebook == loaded.Rulebook {
		t.Errorf("Load after Fetch reads %s, unasked %t, %v; want the fetched copy", got.Rulebook, got.Unasked, err)
	}
}

// TestFetchMendsAChangedCopyFromTheSource: a fetched copy that was changed is
// refused by a load, though the package is good; a fetch removes it, asks the
// source for the release and says that it placed it again. The package is not
// looked at, by readers that would.
//
// Risk: the change to the cache is passed over and never said, or a package's
// copy is placed as the fetched one.
func TestFetchMendsAChangedCopyFromTheSource(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := packageWorld(t, pinOfRelease(sum), lockNaming(t, sum))
	book, err := releasedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(book), map[string]string{"parts.yaml": "layers: [x]\n"})
	rd, asks := packageReaders(w, releaseFiles())
	if got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, rd, repoDir, pinName); err == nil || errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Load = %+v, %v; want the changed copy refused", got, err)
	}
	got, err := fetchFrom(t, w, rd)
	if err != nil || got.State != model.FetchPlaced || !got.Again || got.Sum != sum {
		t.Errorf("Fetch = %+v, %v; want the release placed again with the sum %s", got, err, sum)
	}
	if asks.released != 1 {
		t.Errorf("the release was fetched %d times; want once", asks.released)
	}
	if _, err := w.Ports().Medium.Filled(t.Context(), sum); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Filled = %v; want nothing filled by a fetch", err)
	}
	if _, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, rd, repoDir, pinName); err != nil {
		t.Errorf("Load after Fetch = %v", err)
	}
}

// TestAFirstPinIsFetchedPastThePackage: a pin with no fingerprint has nothing
// to hold a package to, so its release is fetched, whatever the lock names.
//
// Risk: a first pin is set to what is installed.
func TestAFirstPinIsFetchedPastThePackage(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	pin := strings.Replace(pinOfRelease(sum), `"content_hash":"`+sum+`",`, "", 1)
	w := packageWorld(t, pin, lockNaming(t, sum))
	rd, asks := packageReaders(w, releaseFiles())
	if _, err := fetchFrom(t, w, rd); err != nil {
		t.Fatal(err)
	}
	if asks.released != 1 {
		t.Errorf("the release was fetched %d times; want once", asks.released)
	}
	if _, err := w.Ports().Medium.Filled(t.Context(), sum); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Filled = %v; want nothing filled for a first pin", err)
	}
}

// TestARefusedLockNamesNoPlace: a lock gragas does not read names no package.
// A load with no copy says both that the release is not fetched and what is
// wrong with the lock, and a fetch brings the release from its source.
//
// Risk: a place is taken from a lock that was refused, or a broken lock stops
// the command that mends the cache.
func TestARefusedLockNamesNoPlace(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := packageWorld(t, pinOfRelease(sum), strings.Replace(lockNaming(t, sum), `"format":3`, `"format":99`, 1))
	rd, asks := packageReaders(w, releaseFiles())
	_, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, rd, repoDir, pinName)
	if fe, ok := errors.AsType[*project.FileError](err); !errors.Is(err, port.ErrNotFetched) || !ok || fe.Path != project.LockPath {
		t.Errorf("Load = %v; want the release not fetched and the lock refused", err)
	}
	got, err := fetchFrom(t, w, rd)
	if err != nil || got.State != model.FetchPlaced || asks.released != 1 {
		t.Errorf("Fetch = %+v, %v after %d fetches; want the release fetched once", got, err, asks.released)
	}
	for _, at := range asks.entries {
		if at.Package != "" {
			t.Errorf("a refused lock names the place %q", at.Package)
		}
	}
}

// TestAtLockHoldsThePackageToTheLocksFingerprint: where the pin was moved past
// the lock, the lock's release is looked for under the lock's own version and
// fingerprint, so a package of the pin's release is not taken for it.
//
// Risk: the new release's package is read as the one the lock holds.
func TestAtLockHoldsThePackageToTheLocksFingerprint(t *testing.T) {
	t.Parallel()
	w, l := bumpedPin(t, false)
	lock := lockOf("1.0.0")
	lock.Fingerprint, lock.Package = releaseSum(t), packageAt
	want := model.ProjectRelease{Root: l.Root, Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0", Fingerprint: lock.Fingerprint, Package: packageAt}
	pins := map[string]string{"parts.yaml": "layers: []\n", "added.yaml": "x: 1\n"}
	// in this order: the second fills the copy the first must not find
	for _, c := range []struct {
		name  string
		files map[string]string
		taken bool
	}{{"the pin's package", pins, false}, {"the lock's package", releaseFiles(), true}} {
		rd, asks := packageReaders(w, c.files)
		got, err := project.AtLock(t.Context(), w.Ports().Tree, rd, l, lock, held)
		if c.taken != (err == nil) {
			t.Errorf("%s: AtLock = %+v, %v; want it taken: %t", c.name, got, err, c.taken)
		}
		if !slices.Equal(asks.entries, []model.ProjectRelease{want}) {
			t.Errorf("%s: the release was looked for as %+v; want %+v", c.name, asks.entries, want)
		}
	}
}
