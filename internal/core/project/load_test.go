package project_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// the pin's name below a folder, as config.PinFile names it.
const pinName = ".gragas/pin.json"

// repoDir is the repository every test loads from, a folder of the world.
const repoDir = "/w/repo"

// git is what a repository's root holds: .git, here a worktree's file.
func git(files map[string]string) map[string]string {
	files[".git"] = "gitdir: elsewhere\n"
	return files
}

// notReady fails the test unless err is a *project.NotReady that ends "not
// ready" and names each of says.
func notReady(t *testing.T, err error, says ...string) {
	t.Helper()
	nr, ok := errors.AsType[*project.NotReady](err)
	if !ok {
		t.Fatalf("Load = %v, want a *project.NotReady", err)
	}
	if nr.Word() != model.NotReady {
		t.Errorf("Word() = %q, want %q", nr.Word(), model.NotReady)
	}
	for _, s := range says {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("Load = %q, want it to name %q", err, s)
		}
	}
}

// TestLoadFindsThePinNearestTheWorkingFolder: from a
// folder of the repository, Load answers the root, the pin and the
// rulebook's root, opened below the folder that holds the pin. A pin nearer
// the working folder wins over the root's, and a start at the root reads the
// root's.
func TestLoadFindsThePinNearestTheWorkingFolder(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, start, pinPath, book string
	}{
		{"from a folder below the root", repoDir + "/src/deep", ".gragas/pin.json", "rulebook"},
		{"from the root", repoDir, ".gragas/pin.json", "rulebook"},
		{"from below a nearer pin", repoDir + "/sub/inner", "sub/.gragas/pin.json", "sub/rulebook"},
		{"from the nearer pin's own folder", repoDir + "/sub", "sub/.gragas/pin.json", "sub/rulebook"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed(repoDir, git(map[string]string{
				".gragas/pin.json":     cleanPin,
				"rulebook/parts.yaml":  "root\n",
				"src/deep/a.go":        "package a\n",
				"sub/.gragas/pin.json": cleanPin,
				"sub/rulebook/x.yaml":  "sub\n",
				"sub/inner/b.go":       "package b\n",
			}))
			tree := w.Ports().Tree
			got, err := project.Load(t.Context(), tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, c.start, pinName)
			if err != nil {
				t.Fatalf("Load(%s) = %v", c.start, err)
			}
			book, err := tree.OpenIn(root, c.book)
			if err != nil {
				t.Fatalf("OpenIn(%s) = %v", c.book, err)
			}
			if got.Root != root || got.PinPath != c.pinPath || got.Rulebook != book || got.Pin.Rulebook != "fixture-base" {
				t.Errorf("Load(%s) = %+v, want the root %s, the pin %s and the rulebook %s", c.start, got, root, c.pinPath, book)
			}
		})
	}
}

// TestLoadNeverReadsAPinAboveTheRepository is the planted case of line 2: a
// pin in the folder above the repository, with a rulebook beside it, is
// never read, from a folder of the repository or from its root; the walk
// stops at the root, and the project is not ready.
func TestLoadNeverReadsAPinAboveTheRepository(t *testing.T) {
	t.Parallel()
	for _, start := range []string{repoDir + "/src", repoDir} {
		t.Run(start, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed("/w", map[string]string{".gragas/pin.json": cleanPin, "rulebook/parts.yaml": "above\n"})
			w.Seed(repoDir, git(map[string]string{"src/a.go": "package a\n"}))
			got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, start, pinName)
			if err == nil {
				t.Fatalf("Load(%s) = %+v, nil: the pin above the repository was read", start, got)
			}
			notReady(t, err, pinName, repoDir)
		})
	}
}

// TestLoadOutsideARepositoryIsNotReady: with no .git at or above the working
// folder, a pin there is no project; Load says .git was looked for.
func TestLoadOutsideARepositoryIsNotReady(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed("/w", map[string]string{".gragas/pin.json": cleanPin, "rulebook/parts.yaml": "x\n", "src/a.go": "package a\n"})
	_, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, "/w/src", pinName)
	notReady(t, err, ".git", "/w/src")
}

// TestLoadWithNoPinIsNotReady: a repository with no pin, from its root or a
// folder in it, is not ready, and Load says what it looked for and from
// where.
func TestLoadWithNoPinIsNotReady(t *testing.T) {
	t.Parallel()
	for start, from := range map[string]string{repoDir + "/src": "src", repoDir: "the repository's root"} {
		t.Run(start, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed(repoDir, git(map[string]string{"src/a.go": "package a\n", "rulebook/parts.yaml": "x\n"}))
			_, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, start, pinName)
			notReady(t, err, pinName, from)
		})
	}
}

// TestLoadRefusesAPinItCannotRead: a pin that is there and is a folder, that
// cannot be read (here its folder is a link, which no read follows), or that
// ParsePin refuses, is refused by its path, never passed over for the good
// pin at the root.
func TestLoadRefusesAPinItCannotRead(t *testing.T) {
	t.Parallel()
	const near = "sub/.gragas/pin.json"
	cases := []struct {
		name  string
		files map[string]string
		link  string
	}{
		{"a folder", map[string]string{near + "/x": "x\n"}, ""},
		{"a pin whose folder is a link", map[string]string{near: cleanPin, "real/pin.json": cleanPin}, "sub/.gragas"},
		{"a pin ParsePin refuses", map[string]string{near: "{\"rulebook\":[\n"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := git(map[string]string{".gragas/pin.json": cleanPin, "rulebook/parts.yaml": "x\n", "sub/rulebook/y.yaml": "y\n"})
			maps.Copy(files, c.files)
			root := w.Seed(repoDir, files)
			if c.link != "" {
				w.Link(root, c.link, "../real")
			}
			got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir+"/sub", pinName)
			if err == nil {
				t.Fatalf("Load = %+v, nil: the pin at %s was passed over", got, near)
			}
			pe, ok := errors.AsType[*project.PinError](err)
			if !ok || pe.Path != near {
				t.Errorf("Load = %v, want a *project.PinError naming %s", err, near)
			}
		})
	}
}

// statRefused is the fake's Tree with Stat of one path failing as a fault
// other than absence does. The fake's own Stat answers only absence, so
// this is how a run reaches the refusal.
type statRefused struct {
	port.Tree
	path string
}

func (s statRefused) Stat(root model.Root, p string) (model.Entry, error) {
	if p == s.path {
		return model.Entry{}, &fs.PathError{Op: "stat", Path: p, Err: fs.ErrPermission}
	}
	return s.Tree.Stat(root, p)
}

// TestLoadRefusesAPinItCannotStat: a pin whose Stat fails with anything but
// absence is refused by its path, never passed over for the good pin at the
// root.
func TestLoadRefusesAPinItCannotStat(t *testing.T) {
	t.Parallel()
	const near = "sub/.gragas/pin.json"
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{".gragas/pin.json": cleanPin, near: cleanPin, "rulebook/parts.yaml": "x\n", "sub/rulebook/y.yaml": "y\n"}))
	got, err := project.Load(t.Context(), statRefused{w.Ports().Tree, near}, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir+"/sub", pinName)
	if err == nil {
		t.Fatalf("Load = %+v, nil: the pin at %s was passed over", got, near)
	}
	pe, ok := errors.AsType[*project.PinError](err)
	if !ok || pe.Path != near || !strings.Contains(pe.Error(), "cannot be read") {
		t.Errorf("Load = %v, want a *project.PinError saying %s cannot be read", err, near)
	}
}

// TestLoadRefusesASourceThroughALinkOut is the planted case of line 3: a
// source that is a link leading out of the repository matches
// port.ErrOutside, and no root is answered. The control: a link that stays
// inside opens as the folder it leads to.
func TestLoadRefusesASourceThroughALinkOut(t *testing.T) {
	t.Parallel()
	load := func(t *testing.T, target string) (project.Loaded, model.Root, port.Tree, error) {
		t.Helper()
		w := porttest.NewWorld(t)
		w.Seed("/w", map[string]string{"outside/parts.yaml": "outside\n"})
		root := w.Seed(repoDir, git(map[string]string{".gragas/pin.json": with(t, "source", "book"), "rulebook/parts.yaml": "x\n"}))
		w.Link(root, "book", target)
		got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
		return got, root, w.Ports().Tree, err
	}
	t.Run("out", func(t *testing.T) {
		t.Parallel()
		got, _, _, err := load(t, "../outside")
		if !errors.Is(err, port.ErrOutside) || got.Rulebook != "" {
			t.Errorf("Load = %+v, %v, want no root and port.ErrOutside", got, err)
		}
		if err != nil && !strings.Contains(err.Error(), "book") {
			t.Errorf("Load = %v, want it to name the source", err)
		}
	})
	t.Run("the control: inside", func(t *testing.T) {
		t.Parallel()
		got, root, tree, err := load(t, "rulebook")
		if err != nil {
			t.Fatalf("Load = %v", err)
		}
		if want, err := tree.OpenIn(root, "rulebook"); err != nil || got.Rulebook != want {
			t.Errorf("Load's rulebook = %q, want %q (%v)", got.Rulebook, want, err)
		}
	})
}

// TestLoadRefusesASourceThatIsNotThere: a source no folder is at is not
// ready, naming the path.
func TestLoadRefusesASourceThatIsNotThere(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{".gragas/pin.json": cleanPin, "src/a.go": "package a\n"}))
	got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if got.Rulebook != "" {
		t.Errorf("Load's rulebook = %q, want none", got.Rulebook)
	}
	notReady(t, err, "rulebook", "is not there")
	if _, ok := errors.AsType[*project.NoSource](err); !ok {
		t.Errorf("Load's error = %v, want a *NoSource", err)
	}
}

// TestLoadRefusesASourceThatIsAFile: a source that is a file is not ready,
// naming the path.
func TestLoadRefusesASourceThatIsAFile(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{".gragas/pin.json": cleanPin, "rulebook": "a file\n"}))
	got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if got.Rulebook != "" {
		t.Errorf("Load's rulebook = %q, want none", got.Rulebook)
	}
	notReady(t, err, "rulebook", "is a file")
	if _, ok := errors.AsType[*project.NoSource](err); !ok {
		t.Errorf("Load's error = %v, want a *NoSource", err)
	}
}

// unopened is a tree that opens no folder in another, and answers err with
// the folder's name before it, as a real one does.
type unopened struct {
	port.Tree
	err error
}

func (u unopened) OpenIn(_ model.Root, dir string) (model.Root, error) {
	return "", fmt.Errorf("open %s: %w", dir, &fs.PathError{Op: "open", Path: dir, Err: u.err})
}

// TestAFolderThatDoesNotOpenIsNamedOnlyWhenItMayBeShown: a folder of the
// repository may be spelled as an address with a login in it, and one that
// does not open is refused for the same cause, without its name. Risk: a
// login typed for an address is printed as the name of a folder.
func TestAFolderThatDoesNotOpenIsNamedOnlyWhenItMayBeShown(t *testing.T) {
	t.Parallel()
	const word = "made-up"
	broken := errors.New("the disk is gone")
	for name, c := range map[string]struct {
		err  error
		says string
	}{
		"not there":       {fs.ErrNotExist, "is not there"},
		"outside":         {port.ErrOutside, "leaves the repository"},
		"a file":          {broken, "is a file, not a folder"},
		"any other fault": {broken, broken.Error()},
	} {
		for source, shown := range map[string]bool{"books/" + word: true, word + "@host.example/r": false, "team/" + word + "@host.example": false} {
			t.Run(name+" "+source, func(t *testing.T) {
				t.Parallel()
				files := map[string]string{".gragas/pin.json": strings.Replace(cleanPin, `"source":"rulebook"`, `"source":"`+source+`"`, 1)}
				if name == "a file" {
					files[source] = "a file\n"
				}
				w := porttest.NewWorld(t)
				w.Seed(repoDir, git(files))
				p := w.Ports()
				_, err := project.Load(t.Context(), unopened{p.Tree, c.err}, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
				if err == nil || !errors.Is(err, c.err) && name != "a file" || !strings.Contains(err.Error(), c.says) {
					t.Fatalf("Load = %v, want %v, saying %q", err, c.err, c.says)
				}
				if strings.Contains(err.Error(), word) != shown {
					t.Errorf("Load says %q, want the folder shown: %v", err, shown)
				}
				for e := errors.Unwrap(err); e != nil && !shown; e = errors.Unwrap(e) {
					if strings.Contains(e.Error(), word) {
						t.Errorf("the cause of Load says %q, want no folder", e)
					}
				}
				if !shown && !strings.Contains(err.Error(), model.SourceMend) {
					t.Errorf("Load says %q, want what to write instead", err)
				}
			})
		}
	}
}

// releaseFrom is where the release a pin names is fetched from, and
// pinOfRelease pins its version 1.0.0 by the content hash hash.
const releaseFrom = "https://example.com/rulebook.git"

func pinOfRelease(hash string) string {
	return `{"content_hash":"` + hash + `","format":1,"rulebook":"rulebook","source":"` + releaseFrom + `","tags":["part:base"],"version":"1.0.0"}` + "\n"
}

// fetchedRelease seeds the release v1.0.0 of releaseFrom, fetches it into
// the world's releases cache, and answers its root and its tree's sum.
func fetchedRelease(t *testing.T, w *porttest.World) (model.Root, string) {
	t.Helper()
	w.SeedRelease(releaseFrom, "v1.0.0", map[string]string{"parts.yaml": "layers: []\n"})
	r := w.Ports().Remote
	book, err := releasedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	return book, sum
}

// TestLoadOfAReleaseNotFetchedIsNotReady: a pin of a release whose tag the
// releases cache holds no copy of is not ready, naming the pin's version line
// and the line that fetches it, and nothing is fetched: the release is there
// to fetch, and the cache still holds no copy after Load.
func TestLoadOfAReleaseNotFetchedIsNotReady(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedRelease(releaseFrom, "v1.0.0", map[string]string{"parts.yaml": "layers: []\n"})
	w.Seed(repoDir, git(map[string]string{pinName: pinOfRelease("t2:" + strings.Repeat("0", 64))}))
	got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if got.Rulebook != "" {
		t.Errorf("Load's rulebook = %q, want none", got.Rulebook)
	}
	notReady(t, err, pinName+":1:", "rulebook not fetched", "release 1.0.0 of rulebook from "+releaseFrom, project.FetchLine)
	if !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("Load = %v, want it to wrap port.ErrNotFetched", err)
	}
	if _, err := cachedRoot(t.Context(), w.Ports().Medium, releaseFrom, "v1.0.0"); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("after Load, Fetched = %v, want port.ErrNotFetched: Load fetched", err)
	}
}

// TestLoadOfAFetchedReleaseReadsTheCachedCopy: a pin whose content_hash is
// the cached copy's sum loads that copy as the rulebook.
func TestLoadOfAFetchedReleaseReadsTheCachedCopy(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	book, sum := fetchedRelease(t, w)
	w.Seed(repoDir, git(map[string]string{pinName: pinOfRelease(sum)}))
	got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if err != nil {
		t.Fatalf("Load = %v", err)
	}
	if got.Rulebook != book || got.Pin.Version != "1.0.0" || got.PinPath != pinName {
		t.Errorf("Load = %+v, want the rulebook %s at version 1.0.0 from %s", got, book, pinName)
	}
	// The copy is opened by the Tree, as host/fs's Tree reads only a root it
	// opened: the world's refuses a fetched root until it is.
	if b, err := w.Ports().Tree.Read(got.Rulebook, "parts.yaml"); err != nil || string(b) != "layers: []\n" {
		t.Errorf("the loaded rulebook's parts.yaml = %q, %v; want the release's, read through the Tree", b, err)
	}
}

// TestLoadRefusesACachedReleaseWhoseHashDiffers: a byte planted in the cached
// copy after its fetch, and a pin naming another hash, are each refused at
// the content_hash line, naming both hashes, and the copy is not read.
func TestLoadRefusesACachedReleaseWhoseHashDiffers(t *testing.T) {
	t.Parallel()
	other := "t2:" + strings.Repeat("a", 64)
	cases := []struct {
		name  string
		plant bool
		pin   func(sum string) string
	}{
		{"a byte planted in the copy", true, func(sum string) string { return sum }},
		{"a pin naming another tree", false, func(string) string { return other }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			book, sum := fetchedRelease(t, w)
			if c.plant {
				w.Seed(string(book), map[string]string{"parts.yaml": "layers: [x]\n"})
			}
			r := w.Ports().Remote
			now, err := r.Sum(t.Context(), book)
			if err != nil {
				t.Fatal(err)
			}
			want := c.pin(sum)
			w.Seed(repoDir, git(map[string]string{pinName: pinOfRelease(want)}))
			got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: r}, repoDir, pinName)
			if got.Rulebook != "" {
				t.Errorf("Load's rulebook = %q, want none", got.Rulebook)
			}
			pe, ok := errors.AsType[*project.PinError](err)
			if !ok {
				t.Fatalf("Load = %v, want a *project.PinError", err)
			}
			for _, s := range []string{pinName + ":1:", "content hash " + now, "content_hash is " + want} {
				if !strings.Contains(pe.Error(), s) {
					t.Errorf("Load = %q, want it to name %q", pe, s)
				}
			}
		})
	}
}

// TestLoadOfAReleaseWithNoGitIsNotReady: with a Remote that answers
// ErrUnavailable, a run whose settings name no git, a pinned release is not
// ready, naming programs.git and GRAGAS_GIT.
func TestLoadOfAReleaseWithNoGitIsNotReady(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{pinName: pinOfRelease("t2:" + strings.Repeat("0", 64))}))
	w.RemoteMissing()
	got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
	if got.Rulebook != "" {
		t.Errorf("Load's rulebook = %q, want none", got.Rulebook)
	}
	notReady(t, err, pinName+":1:", "release 1.0.0 of rulebook", "programs.git", "GRAGAS_GIT")
}

// TestLoadRefusesAYAMLPinByName: a folder that holds the pin in YAML, the
// form before JSON, and no pin.json, is refused by the YAML file's name,
// unread, in the folder of the path or one above it; and a pin.json beside
// it is read. Risk: a project whose pin gragas no longer reads told only that
// it has no pin, and so asked to run init over the pin it has.
func TestLoadRefusesAYAMLPinByName(t *testing.T) {
	t.Parallel()
	const yamlPin = "rulebook: fixture-base\nsource: rulebook\nparts: [base]\nformat: 3\n"
	// oldPin is the YAML pin's path, pinName's with .yaml for its extension.
	oldPin := strings.TrimSuffix(pinName, ".json") + ".yaml"
	for _, row := range []struct{ name, at, here string }{
		{"at the root", oldPin, ""},
		{"above the path", oldPin, "src"},
		{"nearer than the root", "sub/" + oldPin, "sub/src"},
	} {
		w := porttest.NewWorld(t)
		w.Seed(repoDir, git(map[string]string{row.at: yamlPin, "rulebook/parts.yaml": "x\n", "sub/src/a.go": "package a\n", "src/a.go": "package a\n"}))
		_, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir+"/"+row.here, pinName)
		var pe *project.PinError
		if !errors.As(err, &pe) || !strings.HasPrefix(err.Error(), row.at+": is the pin in YAML, which this gragas does not read: it names no version") {
			t.Errorf("%s: Load = %v, want the YAML pin refused by its name", row.name, err)
		}
	}
	w := porttest.NewWorld(t)
	w.Seed(repoDir, git(map[string]string{".gragas/pin.json": cleanPin, oldPin: yamlPin, "rulebook/parts.yaml": "x\n"}))
	if got, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName); err != nil || got.Pin.Rulebook != "fixture-base" {
		t.Errorf("Load beside a pin.json = %+v, %v, want the JSON pin read", got.Pin, err)
	}
}
