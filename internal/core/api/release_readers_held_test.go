package coreapi_test

import (
	"errors"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// swappedFile is a tree whose file at has other bytes at each read of it: as
// one changed or put in the release after it was walked.
type swappedFile struct {
	port.Tree
	at string
}

func (s swappedFile) Read(root model.Root, at string) ([]byte, error) {
	if at == s.at {
		return []byte("{}\n"), nil
	}
	return s.Tree.Read(root, at)
}

func (s swappedFile) ReadWithin(root model.Root, at string, limit int64, names port.Names) ([]byte, error) {
	if at == s.at {
		return []byte("{}\n"), nil
	}
	return s.Tree.ReadWithin(root, at, limit, names)
}

// TestEveryReaderOfAPinnedReleaseHoldsWhatItReads: a command that reads a file
// of the pinned release beside its load refuses one the walk does not hold.
//
// Risk: a command answers from a file the fingerprint does not cover. Planted:
// any one reader given the unheld tree answers without the refusal.
func TestEveryReaderOfAPinnedReleaseHoldsWhatItReads(t *testing.T) {
	t.Parallel()
	const upstream, shipped = "upstream/lint-b.flat.json", "presets/counted/counted.conf"
	for name, c := range map[string]struct {
		at  string
		run func(t *testing.T, at string) error
	}{
		"check, the files a release with no bundle ships": {shipped, func(t *testing.T, at string) error {
			t.Helper()
			w, l, a := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "v1.0.0")
			l.Pin.Version = "1.0.0"
			walkedPin(t, w, &l)
			a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "counted", Files: []string{"counted.conf"}, Directive: "nolint"})
			p := w.Ports()
			p.Sandbox = &scriptedSandbox{level: model.Isolated}
			p.Tree = swappedFile{p.Tree, at}
			_, err := coreapi.CheckProjectLoaded(t.Context(), p, l, a)
			return err
		}},
		"status, the proof grid": {proof.Path, func(t *testing.T, at string) error {
			t.Helper()
			w, root, _, _ := pinnedProject(t, "1.1.0")
			book, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.1.0")
			if err != nil {
				t.Fatal(err)
			}
			w.Seed(string(book), releaseBook(testedAt("0.1.0"), "k"))
			sum, err := w.Ports().Remote.Sum(t.Context(), book)
			if err != nil {
				t.Fatal(err)
			}
			w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
			w.Seed(string(root), map[string]string{".git": "gitdir: elsewhere\n", ".gragas/lock.json": relock(t, w.World, root, sum),
				".gragas/pin.json": `{"format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"],"version":"1.1.0"}` + "\n"})
			p := w.Ports()
			p.Tree = swappedFile{p.Tree, at}
			_, err = coreapi.StatusAt(t.Context(), p, string(root), ".gragas/pin.json", coreapi.StatusAsk{Engine: "v1.0.0"})
			return err
		}},
		"coverage, the upstream sets": {upstream, func(t *testing.T, at string) error {
			t.Helper()
			e := explainWorldOf(t, func(files map[string]string) { maps.Copy(files, map[string]string{upstream: "{}\n\n"}) })
			// explain fetches the release, which coverage reads from the cache
			if _, err := e.explain(t, "", untooled); err != nil {
				t.Fatal(err)
			}
			p := e.Ports()
			p.Tree = swappedFile{p.Tree, at}
			_, err := coreapi.CoverageProject(t.Context(), p, string(e.root), ".gragas/pin.json", e.ask)
			return err
		}},
		"explain, the package a build is named by": {"package.json", func(t *testing.T, at string) error {
			t.Helper()
			e := explainWorld(t, nil)
			p := e.Ports()
			p.Tree = swappedFile{p.Tree, at}
			_, err := coreapi.ExplainProject(t.Context(), p, string(e.root), ".gragas/pin.json", []string{untooled}, e.ask)
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := c.run(t, c.at)
			if err == nil || !strings.Contains(err.Error(), c.at) || !coreapi.RefusedRelease(err) {
				t.Errorf("err = %v, want the release refused over %s", err, c.at)
			}
		})
	}
}

// addedWhenAsked is a tree that puts a file in the release as the load looks
// for it by name, after the folder was listed.
type addedWhenAsked struct {
	port.Tree
	w     *porttest.World
	at    string
	files map[string]string
}

func (a addedWhenAsked) put(root model.Root, at string) {
	if at == a.at && strings.HasPrefix(string(root), releasesCache) {
		a.w.Seed(string(root), a.files)
	}
}

func (a addedWhenAsked) Stat(root model.Root, at string) (model.Entry, error) {
	a.put(root, at)
	return a.Tree.Stat(root, at)
}

func (a addedWhenAsked) ReadWithin(root model.Root, at string, limit int64, names port.Names) ([]byte, error) {
	a.put(root, at)
	return a.Tree.ReadWithin(root, at, limit, names)
}

var arguments = regexp.MustCompile(`\([^()]*\)`)

// emptyTables answers a query of tables that hold the rulebook's one row and
// nothing else, so that a load of them succeeds.
func emptyTables(query string) model.StoreRows {
	selected, from, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(query), "SELECT "), " FROM ")
	var rows model.StoreRows
	for c := range strings.SplitSeq(arguments.ReplaceAllString(selected, ""), ",") {
		// a column is named by the last word of its expression
		words := strings.Fields(c)
		rows.Columns = append(rows.Columns, strings.Trim(path.Ext("." + words[len(words)-1])[1:], `"`))
	}
	if strings.Fields(from)[0] == "rulebook" {
		rows.Rows = [][]any{{"base", "example", "1.1.0", "en", "0.9.0", "https://docs.example", nil, nil, "open", "tested", "CC-BY-4.0", "Apache-2.0", "MIT", int64(40), int64(0), int64(2), int64(180), nil, true, false, nil}}
	}
	return rows
}

// TestARefusalTheTableLoadTurnsIntoAFindingEndsTheRead: a parent read from its
// tables is refused though the load answers the refused file with a finding,
// which no one reads there.
//
// Risk: a release changed while it is read is taken as whole.
func TestARefusalTheTableLoadTurnsIntoAFindingEndsTheRead(t *testing.T) {
	t.Parallel()
	const late = "rulebook.yaml"
	files := map[string]string{release.RulebookTable: `{"contract":3,"name":"example","version":"1.1.0"}` + "\n"}
	w, _, _, _ := pinnedProject(t, "1.1.0")
	book, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(book), files)
	sum, err := w.Ports().Remote.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	w.SeedTag(bookFrom, "v1.1.0", strings.Repeat("ab", 20), porttest.TagMessage("example", "1.1.0", sum))
	grown := maps.Clone(files)
	grown[late] = "x\n"
	w.SeedStore(porttest.StoreSeed{Others: emptyTables})
	p := w.Ports()
	p.Tree = addedWhenAsked{Tree: p.Tree, w: w.World, at: late, files: grown}
	err = coreapi.ReadPinnedParent(t.Context(), p, releasesCache, bookFrom, "1.1.0", sum)
	if err == nil || !strings.Contains(err.Error(), late+" was put in") {
		t.Errorf("err = %v, want the release refused over %s", err, late)
	}
}

// TestAFolderGoneSinceTheWalkIsRefused: a folder the walk had a file below is
// not answered as one the release never had.
//
// Risk: a release that lost its checker code is read as one with none.
func TestAFolderGoneSinceTheWalkIsRefused(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/release", map[string]string{"kept": "x\n"})
	sum := map[string]string{"checkers/a.go": "of the walk"}
	if err := coreapi.StatHeld(w.Ports().Tree, root, sum, "checkers"); !errors.As(err, new(*release.Refused)) {
		t.Errorf("the folder that went: err = %v, want the release refused", err)
	}
	if err := coreapi.StatHeld(w.Ports().Tree, root, sum, "check"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder the walk never had: err = %v, want it not there", err)
	}
	if err := coreapi.ReadHeld(w.Ports().Tree, root, sum, "checkers", 0); !errors.As(err, new(*release.Refused)) {
		t.Errorf("the folder that went, asked by a read of no bytes: err = %v, want the release refused", err)
	}
	if err := coreapi.ReadHeld(w.Ports().Tree, root, sum, "check", 0); !errors.Is(err, fs.ErrNotExist) || errors.As(err, new(*release.Refused)) {
		t.Errorf("a folder the walk never had, asked by a read of no bytes: err = %v, want it not there", err)
	}
}
