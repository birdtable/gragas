package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// fixtureFile is one file every fixture holds.
const fixtureFile = "fixture/cases.json"

// fixtureWorld is main's world over a working folder here and a folder
// elsewhere, both on the disk, and the request that writes the fixture.
func fixtureWorld(t *testing.T) (p port.Ports, here, elsewhere string, ask model.FixtureRequest) {
	t.Helper()
	base, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{CacheDir: filepath.Join(base, "cache"), StateDir: filepath.Join(base, "state"), ConfigDir: filepath.Join(base, "config")}
	here, elsewhere = filepath.Join(base, "here"), filepath.Join(base, "elsewhere")
	for _, d := range []string{cfg.CacheDir, cfg.StateDir, here, elsewhere} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p = testWorld(t, nil, cfg)
	return p, here, elsewhere, model.FixtureRequest{Apply: true, Here: opened(t, p, here), Engine: "test", Run: "run-1"}
}

// TestTheContractFixtureIsOneRunOfTheJournal: the fixture is written as one
// run, ended done, in the working folder's journal where the folder lies below
// it and in the folder's own where it does not, or where its path is none a
// plan may name or one the journal may not show. The folder holds the files
// and nothing of the journal's. Risk: a run stopped halfway that journal
// recover does not find, or a folder that was written before and is refused
// now.
func TestTheContractFixtureIsOneRunOfTheJournal(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folder string // below here, or "" for the folder elsewhere
		below  bool
	}{
		"below the working folder":         {"out/deep", true},
		"the working folder itself":        {".", false},
		"elsewhere":                        {"", false},
		"below, a name with a glob's sign": {"out[1]", false},
		"below, a name a plan refuses":     {"git~7", false},
		"below, an address with a login":   {"made@host.example", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, here, dir, ask := fixtureWorld(t)
			if c.folder != "" {
				dir = filepath.Join(here, filepath.FromSlash(c.folder))
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			ask.Out = filepath.ToSlash(dir)
			got, err := coreapi.ContractFixture(t.Context(), p, ask)
			if err != nil || !got.Wrote {
				t.Fatalf("ContractFixture = %+v, %v; want it written", got, err)
			}
			holder, other := opened(t, p, dir), ask.Here
			if c.below {
				holder, other = other, holder
			}
			runs, err := p.FileJournal.Runs(holder)
			if err != nil || len(runs) != 1 || runs[0].Outcome != model.RunDone || len(runs[0].Kept) != len(got.Files) {
				t.Fatalf("the journal of %s holds %+v, %v; want one run done of %d files", holder, runs, err, len(got.Files))
			}
			if extra := coreapi.ExtraOf(runs[0]); extra.Command != "gragas contract fixture" || strings.Contains(runs[0].Kept[0].Path, "@") {
				t.Errorf("the run is kept as %+v, its first file %s", extra, runs[0].Kept[0].Path)
			}
			if holder != other {
				if runs, err := p.FileJournal.Runs(other); err != nil || len(runs) != 0 {
					t.Errorf("the journal of %s holds %+v, %v; want nothing", other, runs, err)
				}
			}
			if held := filesBelow(t, dir); len(held) != len(got.Files) {
				t.Errorf("the folder holds %d files, want the fixture's %d alone: %v", len(held), len(got.Files), held)
			}
		})
	}
}

// TestTheContractFixtureIsWrittenThroughALinkedFolder: a folder below the
// working folder that is a link to one elsewhere is written where it leads, as
// a root of its own. Risk: a path below the working folder that the run then
// refuses, since it leaves by the link.
func TestTheContractFixtureIsWrittenThroughALinkedFolder(t *testing.T) {
	t.Parallel()
	p, here, elsewhere, ask := fixtureWorld(t)
	link := filepath.Join(here, "out")
	testenv.Link(t, elsewhere, link)
	ask.Out = filepath.ToSlash(link)
	if got, err := coreapi.ContractFixture(t.Context(), p, ask); err != nil || !got.Wrote {
		t.Fatalf("ContractFixture = %+v, %v; want it written", got, err)
	}
	if _, err := os.Lstat(filepath.Join(elsewhere, filepath.FromSlash(fixtureFile))); err != nil {
		t.Errorf("the folder the link leads to: %v", err)
	}
}

// halfway is a journal whose changes write some files and then fail.
type halfway struct {
	port.FileJournal
	left int
}

func (h *halfway) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := h.FileJournal.Begin(root, run, extra)
	return &halfChange{FileChange: ch, h: h}, err
}

type halfChange struct {
	port.FileChange
	h *halfway
}

func (c *halfChange) Replace(p string, data []byte, holds string) error {
	if c.h.left--; c.h.left < 0 {
		return errors.New("the disk is full")
	}
	return c.FileChange.Replace(p, data, holds)
}

// TestAContractFixtureThatFailsPutsTheFolderBack: a write that fails after
// some files leaves every file as it was and none of the new ones, and the
// answer says it was not written and why. Risk: a folder half of one fixture
// and half of another, which the suite then reads.
func TestAContractFixtureThatFailsPutsTheFolderBack(t *testing.T) {
	t.Parallel()
	p, here, _, ask := fixtureWorld(t)
	dir := filepath.Join(here, "out")
	old := filepath.Join(dir, filepath.FromSlash(fixtureFile))
	if err := os.MkdirAll(filepath.Dir(old), 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, old, []byte("older"))
	ask.Out = filepath.ToSlash(dir)
	files, err := coreapi.ContractFixture(t.Context(), p, model.FixtureRequest{Out: ask.Out})
	if err != nil {
		t.Fatal(err)
	}
	p.FileJournal = &halfway{FileJournal: p.FileJournal, left: len(files.Files) - 1}
	got, err := coreapi.ContractFixture(t.Context(), p, ask)
	if err == nil || got.Wrote || !strings.Contains(err.Error(), "the disk is full") {
		t.Errorf("ContractFixture = wrote %t, %v; want the disk's error", got.Wrote, err)
	}
	if held := filesBelow(t, dir); len(held) != 1 {
		t.Errorf("the folder holds %v, want the one older file", held)
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != "older" {
		t.Errorf("%s holds %q, %v; want it as it was", old, data, err)
	}
}

// filesBelow is every file below dir.
func filesBelow(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, e := range repotest.ListOrNone(t, dir, "") {
		if !e.Dir {
			out = append(out, filepath.Join(dir, filepath.FromSlash(e.Path)))
		}
	}
	return out
}
