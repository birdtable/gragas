package release_test

import (
	"context"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const installed = "/project/node_modules/@example/rules"

// packageMedium is the world's medium as a project with an installed package
// asks it: Held answers the fetched copy, then the filled one, and with fills
// set fills one from the package. A world whose source is not seeded has
// packageOnly set, and no fetched copy is looked for.
type packageMedium struct {
	port.Medium
	tree        port.Tree
	want        release.Want
	packageOnly bool
	fills       bool
	// put counts the files handed over, and released the calls of Release.
	put, released int
}

func (m *packageMedium) Held(ctx context.Context, from, version string) (model.Placed, error) {
	if !m.packageOnly {
		if got, err := m.Medium.Held(ctx, from, version); !errors.Is(err, port.ErrNotFetched) {
			return got, err
		}
	}
	got, err := release.Filled(ctx, m, m.want)
	if m.fills && errors.Is(err, port.ErrNotFetched) {
		return release.Fill(ctx, m, m.tree, installed, m.want)
	}
	return got, err
}

func (m *packageMedium) Release(ctx context.Context, from, version string) (model.Placed, error) {
	m.released++
	return m.Medium.Release(ctx, from, version)
}

func (m *packageMedium) Fill(ctx context.Context, hash string, files func(func(string, []byte) error) error) (model.Root, error) {
	return m.Medium.Fill(ctx, hash, func(put func(string, []byte) error) error {
		return files(func(at string, data []byte) error {
			m.put++
			return put(at, data)
		})
	})
}

// readTree is a Tree whose List and ReadWithin a test can change.
type readTree struct {
	port.Tree
	list func([]model.Entry) []model.Entry
	read func(at string) error
}

func (r readTree) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	entries, err := r.Tree.List(root, dir, scope)
	if err != nil || r.list == nil || string(root) != installed {
		return entries, err
	}
	return r.list(entries), nil
}

func (r readTree) ReadWithin(root model.Root, at string, most int64, names port.Names) ([]byte, error) {
	if r.read != nil && string(root) == installed {
		if err := r.read(at); err != nil {
			return nil, err
		}
	}
	return r.Tree.ReadWithin(root, at, most, names)
}

// packageWorld is a world with an empty releases cache and files as the
// installed package, and the medium that finds want's copy in it.
func packageWorld(t *testing.T, files map[string]string, want release.Want) (*porttest.World, *packageMedium) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(cache, nil)
	w.Seed(installed, files)
	p := w.Ports()
	return w, &packageMedium{Medium: p.Medium, tree: p.Tree, want: want, packageOnly: true}
}

// heldIn is what release.Held answers through m.
func heldIn(t *testing.T, w *porttest.World, m *packageMedium) (release.Fetched, error) {
	t.Helper()
	p := w.Ports()
	return release.Held(t.Context(), m, p.Remote, p.Tree, cache, m.want)
}

// filledIn fills m's copy from the installed package, and answers its root.
func filledIn(t *testing.T, m *packageMedium) model.Root {
	t.Helper()
	got, err := release.Fill(t.Context(), m, m.tree, installed, m.want)
	if err != nil {
		t.Fatalf("Fill: %v", err)
	}
	if !got.Filled || got.Info != (model.TagInfo{}) {
		t.Fatalf("Fill = %+v; want it marked as filled, with nothing said of a tag", got)
	}
	return got.Root
}

func wantOf(hash string) release.Want {
	return release.Want{Source: source, Version: version, ContentHash: hash, Field: field, Commit: strings.Repeat("c", 40)}
}

// TestAnInstalledPackageFillsTheCacheAndIsReadThere: the release is copied
// whole, less what a package manager and git keep at its root, and is then
// answered from the cache with the lock's commit, whatever becomes of the
// package.
func TestAnInstalledPackageFillsTheCacheAndIsReadThere(t *testing.T) {
	t.Parallel()
	tree := releaseFiles()
	tree["pairs/node_modules/dep/index.js"] = "1\n"
	hash := fingerprintOf(tree)
	files := maps.Clone(tree)
	files["node_modules/dep/index.js"] = "dep\n"
	files[".git/config"] = "x\n"
	w, m := packageWorld(t, files, wantOf(hash))
	if _, err := heldIn(t, w, m); !errors.Is(err, port.ErrNotFetched) {
		t.Fatalf("Held before a copy = %v; want port.ErrNotFetched", err)
	}
	root := filledIn(t, m)
	w.RemoveRoot(installed)
	got, err := heldIn(t, w, m)
	if err != nil {
		t.Fatalf("Held with the package gone: %v", err)
	}
	if got.Root != root || got.Hash != hash || !got.Filled || len(got.List.Files) != len(tree) {
		t.Errorf("Held = %+v; want the copy at %s by its hash, every file listed", got, root)
	}
	if got.Commit != strings.Repeat("c", 40) || got.Moved != nil {
		t.Errorf("Held = %+v; want the lock's commit and nothing moved", got)
	}
}

// TestAFilledCopyChangedInTheCacheIsRefused: the copy is walked on every
// read, and one that changed is refused and left as it is.
func TestAFilledCopyChangedInTheCacheIsRefused(t *testing.T) {
	t.Parallel()
	hash := fingerprintOf(releaseFiles())
	w, m := packageWorld(t, releaseFiles(), wantOf(hash))
	root := filledIn(t, m)
	changed := releaseFiles()
	changed["rulebook.yaml"] = "rulebook: changed\n"
	w.Seed(string(root), changed)
	_, err := heldIn(t, w, m)
	refusedAs(t, err, release.HashMismatch, hash)
	if got, _ := w.File(root, "rulebook.yaml"); got != changed["rulebook.yaml"] {
		t.Errorf("rulebook.yaml is %q after Held; want it left as it was", got)
	}
}

// TestARefusedCopyGivesWayToThePackage: Fetch removes a fetched copy that
// changed, and takes the installed package's in its place, so the source is
// asked for nothing. A filled copy that changed is made anew the same way.
// Planted failure: Release called once the first copy is removed.
func TestARefusedCopyGivesWayToThePackage(t *testing.T) {
	t.Parallel()
	hash := fingerprintOf(releaseFiles())
	changed := releaseFiles()
	changed["rulebook.yaml"] = "rulebook: changed\n"
	for _, c := range []struct {
		name string
		// first places the copy that is then changed
		first func(*testing.T, *packageMedium) model.Root
	}{
		{"a fetched copy", func(t *testing.T, m *packageMedium) model.Root {
			t.Helper()
			got, err := m.Medium.Release(t.Context(), source, version)
			if err != nil {
				t.Fatal(err)
			}
			return got.Root
		}},
		{"a filled copy", filledIn},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := world(t, releaseFiles())
			w.Seed(installed, releaseFiles())
			p := w.Ports()
			m := &packageMedium{Medium: p.Medium, tree: p.Tree, want: wantOf(hash), fills: true}
			w.Seed(string(c.first(t, m)), changed)
			got, err := release.Fetch(t.Context(), port.Readers{Medium: m, Remote: p.Remote}, p.Tree, cache, m.want, nil)
			if err != nil {
				t.Fatalf("Fetch = %v; want the package's copy", err)
			}
			if !got.Filled || got.Fresh || got.Hash != hash || m.released != 0 {
				t.Errorf("Fetch = %+v after %d calls of Release; want the filled copy and no call", got, m.released)
			}
		})
	}
}

// TestAFilledCopyIsNeverMetWithoutAHash: a pin with no hash finds no filled
// copy and fills none.
func TestAFilledCopyIsNeverMetWithoutAHash(t *testing.T) {
	t.Parallel()
	_, m := packageWorld(t, releaseFiles(), wantOf(""))
	_, err := release.Filled(t.Context(), m, m.want)
	refusedAs(t, err, release.HashEmpty)
	_, err = release.Fill(t.Context(), m, m.tree, installed, m.want)
	refusedAs(t, err, release.HashEmpty)
	if m.put != 0 {
		t.Errorf("%d files were handed over; want none", m.put)
	}
}

// TestAPackageThatIsNotAReleaseIsNotTaken: a row no release may have ends the
// copy before the first file is handed over, and a file that is not there any
// more, or is a link by now, ends it where it is.
func TestAPackageThatIsNotAReleaseIsNotTaken(t *testing.T) {
	t.Parallel()
	add := func(e model.Entry) func([]model.Entry) []model.Entry {
		return func(in []model.Entry) []model.Entry { return append(in, e) }
	}
	failing := func(err error) func(string) error {
		return func(at string) error {
			if at == "rulebook.yaml" {
				return err
			}
			return nil
		}
	}
	failed := errors.New("the disk failed")
	for _, c := range []struct {
		name  string
		tree  readTree
		cause release.Cause
		is    error
		judge bool
	}{
		{name: "a link, a pipe or a device", tree: readTree{list: add(model.Entry{Path: "z", Special: true})}, cause: release.FileNotPlain, judge: true},
		{name: "a file over the bound", tree: readTree{list: add(model.Entry{Path: "z", Size: release.MaxFile + 1})}, cause: release.FileNotPlain, judge: true},
		{name: "too many rows", tree: readTree{list: func(in []model.Entry) []model.Entry {
			return append(in, make([]model.Entry, release.MaxEntries)...)
		}}, cause: release.FileNotPlain, judge: true},
		{name: "a file gone since", tree: readTree{read: failing(port.ErrOutside)}, cause: release.FileChanged},
		{name: "a file that is a link by now", tree: readTree{read: failing(port.ErrLinked)}, cause: release.FileChanged},
		{name: "a file that cannot be read", tree: readTree{read: failing(failed)}, is: failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			hash := fingerprintOf(releaseFiles())
			w, m := packageWorld(t, releaseFiles(), wantOf(hash))
			c.tree.Tree = m.tree
			_, err := release.Fill(t.Context(), m, c.tree, installed, m.want)
			if c.is != nil {
				if !errors.Is(err, c.is) {
					t.Errorf("Fill = %v; want %v", err, c.is)
				}
			} else {
				refusedAs(t, err, c.cause)
			}
			if c.judge && m.put != 0 {
				t.Errorf("%d files were handed over first; want none", m.put)
			}
			if _, err := heldIn(t, w, m); !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("Held after it = %v; want port.ErrNotFetched", err)
			}
		})
	}
}

// TestOnlyThePackagesOwnGitAndModulesAreLeftOut: node_modules and .git are left
// out of the copy at the package's root and in those letters alone. In any
// other, or deeper down, a file below one is copied, so the fingerprint counts
// it and the package is not taken.
//
// Risk: files no fingerprint covers lie in a copy that is taken as the
// release. Planted: besideRelease folding case, or asked of each step of the
// path, takes the package without a word.
func TestOnlyThePackagesOwnGitAndModulesAreLeftOut(t *testing.T) {
	t.Parallel()
	for _, at := range []string{".GIT/config", ".Git/config", "pairs/.git/config", "Node_Modules/dep/index.js", "pairs/node_modules/dep/index.js"} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			hash := fingerprintOf(releaseFiles())
			files := releaseFiles()
			files[at] = "x\n"
			w, m := packageWorld(t, files, wantOf(hash))
			if got, err := release.Fill(t.Context(), m, m.tree, installed, m.want); err == nil {
				t.Errorf("Fill = %+v; want the package with %s not taken", got, at)
			}
			if m.put != len(files) {
				t.Errorf("%d files were handed over; want all %d", m.put, len(files))
			}
			if _, err := heldIn(t, w, m); !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("Held after it = %v; want port.ErrNotFetched", err)
			}
		})
	}
}

// TestAPackageIsHeldToAWalkOfTheRelease: a package is the release when it has
// the very files of the walk, less node_modules and .git at its root. One file
// changed, added or gone matches port.ErrOtherFiles, and what could not be read
// whole is an error that does not.
//
// Risk: a file laid beside the release's own is run by a tool and no one is
// told. Planted: the loop over the package's files passing one the walk lacks.
func TestAPackageIsHeldToAWalkOfTheRelease(t *testing.T) {
	t.Parallel()
	held := map[string]string{}
	for at, text := range releaseFiles() {
		held[at] = digest.Hex([]byte(text))
	}
	link := func(in []model.Entry) []model.Entry { return append(in, model.Entry{Path: "z", Link: true}) }
	for name, c := range map[string]struct {
		change  func(files map[string]string)
		tree    readTree
		stopped bool
		other   bool // the files are another release's
		refused bool // or the package is refused some other way
	}{
		"the release":               {change: func(map[string]string) {}},
		"what npm and git keep":     {change: func(f map[string]string) { f["node_modules/dep/index.js"], f[".git/config"] = "1\n", "x\n" }},
		"a file changed":            {change: func(f map[string]string) { f["rulebook.yaml"] += "# changed\n" }, other: true},
		"a file added":              {change: func(f map[string]string) { f["more.js"] = "1\n" }, other: true},
		"a .git in another letters": {change: func(f map[string]string) { f[".GIT/config"] = "x\n" }, other: true},
		"a .git deeper down":        {change: func(f map[string]string) { f["pairs/.git/config"] = "x\n" }, other: true},
		"a file gone":               {change: func(f map[string]string) { delete(f, "rulebook.yaml") }, other: true},
		"a link":                    {change: func(map[string]string) {}, tree: readTree{list: link}, refused: true},
		"a file that is not read":   {change: func(map[string]string) {}, tree: readTree{read: func(string) error { return errors.New("the disk failed") }}, refused: true},
		"a run that was stopped":    {change: func(map[string]string) {}, stopped: true, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := releaseFiles()
			c.change(files)
			_, m := packageWorld(t, files, wantOf(fingerprintOf(releaseFiles())))
			c.tree.Tree = m.tree
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if c.stopped {
				cancel()
			}
			err := release.PackageDiffers(ctx, c.tree, installed, held)
			if (err != nil) != (c.other || c.refused) || errors.Is(err, port.ErrOtherFiles) != c.other {
				t.Errorf("PackageDiffers = %v; want other files %v, refused %v", err, c.other, c.refused)
			}
			if errors.Is(err, context.Canceled) != c.stopped {
				t.Errorf("PackageDiffers = %v; want the run's own end %v", err, c.stopped)
			}
		})
	}
}
