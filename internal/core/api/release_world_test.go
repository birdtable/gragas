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
	w, root := fixtureWorldOf(t, dir, overParent(t, change), repo)
	parentReleased(t, w, bookText(t, fixtureParentBook(t)))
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

// fixtureParent is where the base fixture says its parent is released, and
// fixturePin the content hash it holds that release to, which is no file's
// here.
const (
	fixtureParent = "https://example.com/fixture-parent.git"
	fixturePin    = "t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640"
)

// fixtureParentBook is the parent's stand-in with its one binding of wrapcheck
// where the base fixture's go.errors.1 tightens it: at config, with the same
// options, as a warning. A binding of another target or other options is not
// tightened, and the two would be a conflict.
func fixtureParentBook(t *testing.T) model.Book {
	t.Helper()
	book := standInBook(t)
	b := &book.Rules[0].Bindings[0]
	if b.Key != "wrapcheck" || b.Severity != model.SeverityWarning {
		t.Fatalf("the stand-in's first binding is %+v; want wrapcheck as a warning", b)
	}
	b.Target = model.TargetConfig
	b.Options = map[string]any{"ignorePackageGlobs": []any{"example.com/*"}, "ignoreSigs": []any{".Errorf("}}
	return book
}

// overParent is change with the base fixture's pin of its parent held to the
// release of fixtureParentBook, which parentReleased makes fetchable.
func overParent(t *testing.T, change map[string]string) map[string]string {
	t.Helper()
	_, hash := parentRelease(bookText(t, fixtureParentBook(t)))
	return pinnedTo(t, change, hash)
}

// pinnedTo is change with the base fixture's pin of its parent at hash.
func pinnedTo(t *testing.T, change map[string]string, hash string) map[string]string {
	t.Helper()
	out := maps.Clone(change)
	if out == nil {
		out = map[string]string{}
	}
	if _, ok := out[format.RulebookFile]; !ok {
		out[format.RulebookFile] = filesBelow(t, fixtureBase)[format.RulebookFile]
	}
	out[format.RulebookFile] = strings.Replace(out[format.RulebookFile], fixturePin, hash, 1)
	return out
}

// parentReleased makes the release holding book fetchable where the base
// fixture says its parent is, and gives w a releases cache to keep it in.
func parentReleased(t *testing.T, w *porttest.World, book string) {
	t.Helper()
	files, _ := parentRelease(book)
	w.Seed(releasesCache, nil)
	w.SeedRelease(fixtureParent, parentTag, files)
	readStandIns(w)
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
// files of, which --checkers hands a release, writes it into that checker's folder,
// takes the fixture's checker from its binding, which no proof covers, and
// answers the rulebook's book. The Go analyzers come by --go-analyzers.
func keptAsTables(t *testing.T, w *porttest.World, root model.Root) model.Book {
	t.Helper()
	unbound(t, w, root)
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
			built := path.Join(report.Dir, "checkers", checker, "run.wasm")
			if err := w.Ports().Writer.Replace(root, built, []byte("built\n")); err != nil {
				t.Fatalf("write %s: %v", built, err)
			}
		}
	}
	if len(folders) > 0 {
		w.Seed(builtCheckers, folders)
	}
	return report.Book
}

// unbound takes the checker the fixture's binding names out of each rules file
// of root that names it: a release refuses a checker a binding names with no
// current proof, and the fixture has none.
func unbound(t *testing.T, w *porttest.World, root model.Root) {
	t.Helper()
	p := w.Ports()
	entries, err := p.Tree.List(root, "", model.Every)
	if err != nil {
		t.Fatalf("list %s: %v", root, err)
	}
	for _, e := range entries {
		if e.Dir || !strings.HasSuffix(e.Path, "/rules/errors.jsonl") {
			continue
		}
		data, err := p.Tree.Read(root, e.Path)
		if err != nil {
			t.Fatalf("read %s: %v", e.Path, err)
		}
		if after := strings.Replace(string(data), `"checker":"wrapcheck-plugin",`, "", 1); after != string(data) {
			if err := p.Writer.Replace(root, e.Path, []byte(after)); err != nil {
				t.Fatalf("write %s: %v", e.Path, err)
			}
		}
	}
}

// checkersAsk is planAsk with the built checkers given.
func checkersAsk(t *testing.T, root model.Root, releases coreapi.Releases) coreapi.ReleaseAsk {
	t.Helper()
	ask := planAsk(t, root, releases)
	ask.Inputs.CheckersDir = builtCheckers
	return ask
}
