package coreapi_test

import (
	"maps"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// builtCheckers is the folder a release test hands --checkers.
const builtCheckers = "/built"

// releasableWorld is fixtureWorldOf with the rulebook kept as tables, which a
// release is made from.
func releasableWorld(t *testing.T, dir string, change map[string]string, repo porttest.Repo) (*porttest.World, model.Root) {
	t.Helper()
	return releasableWorldAsAsked(t, dir, oneReviewer(t, change), repo)
}

// releasableWorldAsAsked is releasableWorld with the fixture's own second
// reviewer still asked for.
func releasableWorldAsAsked(t *testing.T, dir string, change map[string]string, repo porttest.Repo) (*porttest.World, model.Root) {
	t.Helper()
	w, root := fixtureWorldOf(t, dir, change, repo)
	keptAsTables(t, w, root)
	checkersCommitted(t, w, root, repo)
	return w, root
}

// checkersCommitted puts the files below checkers/ at root in the HEAD of
// repo: a release looks for a checker's tests among the committed files.
func checkersCommitted(t *testing.T, w *porttest.World, root model.Root, repo porttest.Repo) {
	t.Helper()
	tree := w.Ports().Tree
	entries, err := tree.List(root, "", model.Every)
	if err != nil {
		t.Fatalf("list %s: %v", root, err)
	}
	head := repo.Heads["HEAD"]
	files := maps.Clone(head.Files)
	if files == nil {
		files = map[string]string{}
	}
	found := false
	for _, e := range entries {
		if e.Dir || !strings.HasPrefix(e.Path, "checkers/") {
			continue
		}
		data, err := tree.Read(root, e.Path)
		if err != nil {
			t.Fatalf("read %s: %v", e.Path, err)
		}
		files[e.Path], found = string(data), true
	}
	if !found {
		return
	}
	head.Files = files
	heads := maps.Clone(repo.Heads)
	if heads == nil {
		heads = map[string]porttest.Rev{}
	}
	heads["HEAD"] = head
	repo.Heads = heads
	w.SeedRepo(root, repo)
}

// oneReviewer is change with the rulebook asking for no second reviewer: a
// release refuses a built checker nobody reviewed, and no fixture's history
// reviews one.
func oneReviewer(t *testing.T, change map[string]string) map[string]string {
	t.Helper()
	identity, ok := change[format.RulebookFile]
	if !ok {
		identity = filesBelow(t, fixtureBase)[format.RulebookFile]
	}
	out := maps.Clone(change)
	if out == nil {
		out = map[string]string{}
	}
	out[format.RulebookFile] = strings.Replace(identity, `"checker_second_reviewer": true`, `"checker_second_reviewer": false`, 1)
	return out
}

// keptAsTables seeds the built code of each checker the rulebook at root holds
// files of, which --checkers hands a release, and answers the rulebook's book.
// The Go analyzers come by --go-analyzers.
func keptAsTables(t *testing.T, w *porttest.World, root model.Root) model.Book {
	t.Helper()
	report, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatalf("LoadBook: %v", err)
	}
	entries, err := w.Ports().Tree.List(root, "", model.Every)
	if err != nil {
		t.Fatalf("list %s: %v", root, err)
	}
	folders := map[string]string{}
	for _, e := range entries {
		rest, ok := format.Below(path.Join(report.Dir, "checkers"), e.Path)
		if checker, _, below := strings.Cut(rest, "/"); ok && below && !e.Dir && checker != release.GoAnalyzers {
			folders[checker+"/run.wasm"] = "built\n"
			// the fake opens a folder it was seeded with and no other
			w.Seed(builtCheckers+"/"+checker, map[string]string{"run.wasm": "built\n"})
		}
	}
	if len(folders) > 0 {
		w.Seed(builtCheckers, folders)
	}
	return report.Book
}

// checkersAsk is planAsk with the built checkers given.
func checkersAsk(t *testing.T, root model.Root, releases coreapi.Releases) coreapi.ReleaseAsk {
	t.Helper()
	ask := planAsk(t, root, releases)
	ask.Inputs.CheckersDir = builtCheckers
	return ask
}
