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
	l.Head().Release, l.Head().Version, l.Head().Fingerprint, l.Head().Package = "rulebook", "1.0.0", sum, packageAt
	data, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// recorded is the lock the repository holds.
func recorded(t *testing.T, tree port.Tree) *model.LockRecord {
	t.Helper()
	data, err := tree.Read(repoDir, project.LockPath)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := project.ReadLockRecord(project.LockPath, data)
	if err != nil {
		t.Fatal(err)
	}
	return &lock
}

// loadRecorded is Load and AtLock at the repository's own lock, through rd.
func loadRecorded(t *testing.T, tree port.Tree, names port.FileNames, rd port.Readers) (project.Loaded, error) {
	t.Helper()
	l, err := project.Load(tree, names, repoDir, pinName)
	if err != nil {
		return l, err
	}
	return project.AtLock(t.Context(), tree, rd, l, recorded(t, tree), held)
}

// packageWorld is a repository with pin and lock whose release is there to
// fetch and not fetched.
func packageWorld(t *testing.T, pin, lock string) *porttest.World {
	t.Helper()
	w := fetchWorld(t)
	w.Seed(repoDir, git(map[string]string{pinName: pin, project.LockPath: lock}))
	return w
}

// fetchFrom is Fetch in w through rd.
func fetchFrom(t *testing.T, w *porttest.World, rd port.Readers) (model.Fetch, error) {
	t.Helper()
	f := from(w.Ports(), "")
	f.Readers = rd
	return project.Fetch(t.Context(), w.Ports().Tree, w.Ports().FileNames, holding(f, recorded(t, w.Ports().Tree)), repoDir, pinName)
}

// TestTheRulebooksOfAProjectAreWhatItRecorded: a pin of a release is one entry,
// whose fingerprint and place are the word of a lock of the same rulebook
// alone, the fingerprint only where it holds the pin's version; a pin of a
// folder has none.
//
// Risk: a lock of another rulebook says where this one's rules are read, or a
// release is held to the fingerprint of another version.
func TestTheRulebooksOfAProjectAreWhatItRecorded(t *testing.T) {
	t.Parallel()
	pin := model.Pin{Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0"}
	bare := model.ProjectRelease{Root: repoDir, Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0"}
	placed := bare
	placed.Package = packageAt
	heldAt := placed
	heldAt.Fingerprint = "t2:2"
	for name, c := range map[string]struct {
		pin  model.Pin
		lock *model.LockRecord
		want []model.ProjectRelease
	}{
		"a folder's pin":             {pin: model.Pin{Rulebook: "rulebook", Source: "book"}, lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "rulebook", Package: packageAt}}}},
		"no lock":                    {pin: pin, want: []model.ProjectRelease{bare}},
		"a lock of the version":      {pin: pin, lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "rulebook", Version: "1.0.0", Fingerprint: "t2:2", Package: packageAt}}}, want: []model.ProjectRelease{heldAt}},
		"a lock of another version":  {pin: pin, lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "rulebook", Version: "0.9.0", Fingerprint: "t2:2", Package: packageAt}}}, want: []model.ProjectRelease{placed}},
		"a lock of another rulebook": {pin: pin, lock: &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "other", Version: "1.0.0", Fingerprint: "t2:2", Package: packageAt}}}, want: []model.ProjectRelease{bare}},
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
// package filled, held to the lock's fingerprint, and fetches nothing. A dry run
// by the same readers then says that the release is missing, and a fetch asks
// the source for it, once; neither looks at the package or its copy.
//
// Risk: a package no source has is held for the fetched release. Planted: Fetch
// reading through rd.For holds the package's copy.
func TestALoadReadsThePackageAndAFetchDoesNot(t *testing.T) {
	t.Parallel()
	sum := releaseSum(t)
	w := packageWorld(t, lockedPin, lockNaming(t, sum))
	rd, asks := packageReaders(w, releaseFiles())
	tree, names := w.Ports().Tree, w.Ports().FileNames
	loaded, err := loadRecorded(t, tree, names, rd)
	if err != nil || !loaded.Unasked || !strings.HasSuffix(string(loaded.Rulebook), strings.TrimPrefix(sum, "t2:")) {
		t.Fatalf("Load reads %s, unasked %t, %v; want the filled copy, named by its hash", loaded.Rulebook, loaded.Unasked, err)
	}
	want := model.ProjectRelease{Root: repoDir, Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0", Fingerprint: sum, Package: packageAt}
	if len(asks.entries) == 0 || slices.ContainsFunc(asks.entries, func(at model.ProjectRelease) bool { return at != want }) || asks.released != 0 {
		t.Errorf("Load looked for %+v and fetched %d times; want %+v and none", asks.entries, asks.released, want)
	}
	asks.entries = nil
	if got, err := project.FetchPlan(t.Context(), tree, names, holding(project.FetchFrom{Readers: rd}, recorded(t, tree)), repoDir, pinName); err != nil || got.State != model.FetchMissing || asks.released != 0 {
		t.Errorf("FetchPlan = %+v, %v after %d fetches; want the release missing and none", got, err, asks.released)
	}
	if got, err := fetchFrom(t, w, rd); err != nil || got.State != model.FetchPlaced || got.Sum != sum || asks.released != 1 {
		t.Errorf("Fetch = %+v, %v after %d fetches; want the release placed from its source, once", got, err, asks.released)
	}
	if len(asks.entries) != 0 {
		t.Errorf("a fetch looked for the package of %+v", asks.entries)
	}
	if got, err := loadRecorded(t, tree, names, rd); err != nil || got.Unasked || got.Rulebook == loaded.Rulebook {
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
	w := packageWorld(t, lockedPin, lockNaming(t, sum))
	book, err := releasedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(book), map[string]string{"parts.yaml": "layers: [x]\n"})
	rd, asks := packageReaders(w, releaseFiles())
	if got, err := loadRecorded(t, w.Ports().Tree, w.Ports().FileNames, rd); err == nil || errors.Is(err, port.ErrNotFetched) {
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
	if _, err := loadRecorded(t, w.Ports().Tree, w.Ports().FileNames, rd); err != nil {
		t.Errorf("Load after Fetch = %v", err)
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
	lock.Head().Fingerprint, lock.Head().Package = releaseSum(t), packageAt
	want := model.ProjectRelease{Root: l.Root, Rulebook: "rulebook", Source: releaseFrom, Version: "1.0.0", Fingerprint: lock.First().Fingerprint, Package: packageAt}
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
