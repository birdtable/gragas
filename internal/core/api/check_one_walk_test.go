package coreapi_test

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// walks counts the walks of each folder, whichever way they are asked for,
// and runs after once the first has been answered.
type walks struct {
	port.Remote
	mu    sync.Mutex
	of    map[model.Root]int
	after func(root model.Root)
}

func (s *walks) count(root model.Root) (first bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.of[root]++
	return s.of[root] == 1
}

func (s *walks) Sum(ctx context.Context, root model.Root) (string, error) {
	s.count(root)
	return s.Remote.Sum(ctx, root)
}

func (s *walks) SumFiles(ctx context.Context, root model.Root) (model.TreeSum, error) {
	first := s.count(root)
	got, err := s.Remote.SumFiles(ctx, root)
	if first && s.after != nil {
		s.after(root)
	}
	return got, err
}

// fileReads counts the reads of each file, by its root and its path.
type fileReads struct {
	port.Tree
	mu sync.Mutex
	of map[model.Root]map[string]int
}

func (r *fileReads) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	r.mu.Lock()
	if r.of[root] == nil {
		r.of[root] = map[string]int{}
	}
	r.of[root][p]++
	r.mu.Unlock()
	return r.Tree.ReadWithin(root, p, limit, names)
}

// pinnedProject is a project pinned to release 1.1.0 of bookFrom, whose lock
// holds the release locked, both in the releases cache; and the cache's copies
// by version.
func pinnedProject(t *testing.T, locked string) (projWorld, model.Root, coreapi.ProjectAsk, map[string]model.Root) {
	t.Helper()
	files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n"}
	w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
	w.SeedAssets(realContractSchemas(t))
	w.Seed(releasesCache, nil)
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	copies, sums, bundles := map[string]model.Root{}, map[string]string{}, map[string]string{}
	for version, key := range map[string]string{"1.0.0": "k", "1.1.0": "absent"} {
		sums[version], bundles[version] = seedRelease(t, w, version, key, true)
		root, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v"+version)
		if err != nil {
			t.Fatal(err)
		}
		copies[version] = root
	}
	files[".gragas/pin.json"] = `{"format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"],"version":"1.1.0"}` + "\n"
	// a release past the lock is read only where its tag states its fingerprint
	w.SeedTag(bookFrom, "v1.1.0", strings.Repeat("ab", 20), porttest.TagMessage("example", "1.1.0", sums["1.1.0"]))
	files[".gragas/lock.json"] = lockOfRelease(locked, bundles[locked], sums[locked])
	w.Seed(string(l.Root), files)
	return w, l.Root, a, copies
}

// TestCheckWalksAPinnedReleaseOnce: check walks the release its pin names
// once, for the fingerprint, the lock's digests and the release's own check
// alike, and reads each of its files once. With the pin bumped
// past the lock the release the lock names is another folder: it is walked
// once too, and judged. The pin's is read as well, for the publishers of its
// checks, each of its files once. The plugins' rows are held to the list of the
// same walk, where check opens plugins.
//
// Risk: each further walk and read is time every run pays, and a file read
// again is one that may have changed since it was judged. Planted: Want.Sum
// left unset in pinned.want walks the release again and reads each file; the
// list the check has not taken for the lock's.
func TestCheckWalksAPinnedReleaseOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, lock string
		walked     []string
		plugins    bool
	}{
		{name: "a lock at the pin", lock: "1.1.0", walked: []string{"1.1.0"}},
		{name: "a pin bumped past its lock", lock: "1.0.0", walked: []string{"1.0.0", "1.1.0"}},
		{name: "a lock at the pin, with plugins", lock: "1.1.0", walked: []string{"1.1.0"}, plugins: true},
		{name: "a pin bumped past its lock, with plugins", lock: "1.0.0", walked: []string{"1.0.0", "1.1.0"}, plugins: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, root, a, copies := pinnedProject(t, c.lock)
			p := w.Ports()
			sums, reads := &walks{Remote: p.Remote, of: map[model.Root]int{}}, &fileReads{Tree: p.Tree, of: map[model.Root]map[string]int{}}
			p.Remote, p.Tree = sums, reads
			if c.plugins {
				p.Bundles = (&packageProject{}).pinnedReaders(p)
				a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: root}
			}
			if _, err := coreapi.CheckProjectAt(t.Context(), p, string(root), ".gragas/pin.json", a); err != nil {
				t.Fatal(err)
			}
			want := map[model.Root]int{}
			for _, version := range c.walked {
				want[copies[version]] = 1
			}
			if !maps.Equal(sums.of, want) {
				t.Errorf("walks = %v, want %v", sums.of, want)
			}
			for version, book := range copies {
				if !slices.Contains(c.walked, version) {
					if len(reads.of[book]) != 0 {
						t.Errorf("reads of release %s = %v, want none", version, reads.of[book])
					}
					continue
				}
				if reads.of[book][format.RulebookFile] != 1 {
					t.Errorf("reads of release %s = %v, want its rulebook.json once", version, reads.of[book])
				}
				for file, n := range reads.of[book] {
					if n != 1 {
						t.Errorf("release %s: %s was read %d times, want once", version, file, n)
					}
				}
			}
		})
	}
}

// TestAReleaseChangedAfterItsWalkIsRefusedInTheCheck: a release whose bundle
// is swapped, or that gains a file, once it was walked is refused by check as
// changed: the bytes read are held to the walk that was judged.
//
// Risk: one walk in place of two gives what else writes to the cache the time
// between them to swap the rules a project is held to. Planted: the digest
// test in listFile and Unlike's in listTree taken out let both through.
func TestAReleaseChangedAfterItsWalkIsRefusedInTheCheck(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ at, text string }{
		"the bundle swapped": {at: format.RulebookFile, text: "\n"},
		"a file added":       {at: "go/errors/added.yaml", text: "rules: []\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, a, copies := pinnedProject(t, "1.1.0")
			files := releaseBook(testedAt("0.1.0"), "absent")
			files[format.RulebookFile] = boundBundle(t, "1.1.0", "absent")
			files[c.at] += c.text // still a bundle the schema takes
			p := w.Ports()
			p.Remote = &walks{Remote: p.Remote, of: map[model.Root]int{}, after: func(walked model.Root) {
				if walked == copies["1.1.0"] {
					w.Seed(string(walked), files)
				}
			}}
			_, err := coreapi.CheckProjectAt(t.Context(), p, string(root), ".gragas/pin.json", a)
			if err == nil || !strings.Contains(err.Error(), "refused ("+string(release.FileChanged)+")") || !strings.Contains(err.Error(), c.at) {
				t.Errorf("err = %v, want the release refused as %s, naming %s", err, release.FileChanged, c.at)
			}
		})
	}
}
