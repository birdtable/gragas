package coreapi_test

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// builtCheckers is the folder a release test hands --checkers.
const builtCheckers = "/built"

// heldLast is the book each world's rulebook last held, by world.
var heldLast sync.Map //nolint:gochecknoglobals // one test world's memory of its last book, safe across parallel tests

// releasableWorld is fixtureWorldOf with the rulebook kept as tables, which a
// release is made from.
func releasableWorld(t *testing.T, dir string, change map[string]string, repo porttest.Repo) (*porttest.World, model.Root) {
	t.Helper()
	w, root := fixtureWorldOf(t, dir, change, repo)
	keptAsTables(t, w, root)
	return w, root
}

// keptAsTables turns the rulebook at root into one kept as tables: the fake
// store holds the book its files say under a rulebook.json, and the files
// that said it are gone. It answers the book.
func keptAsTables(t *testing.T, w *porttest.World, root model.Root) model.Book {
	t.Helper()
	report, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatalf("LoadBook: %v", err)
	}
	tree := w.Ports().Tree
	entries, err := tree.List(root, "", model.Every)
	if err != nil {
		t.Fatalf("list %s: %v", root, err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.Dir {
			continue
		}
		name := e.Path
		if in, ok := format.Below(report.Dir, name); ok {
			top, _, below := strings.Cut(in, "/")
			if path.Ext(in) == ".yaml" && (!below || top == "core" || top == "language" || top == "pairs" || top == "rulemap") {
				continue
			}
		}
		data, err := tree.Read(root, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		files[name] = string(data)
	}
	// a release holds the built code of each checker the rulebook holds
	if _, ok := files[path.Join(report.Dir, "checkers.jsonl")]; !ok {
		built := map[string]string{}
		for name := range files {
			rest, ok := format.Below(path.Join(report.Dir, "checkers"), name)
			checker, _, below := strings.Cut(rest, "/")
			if ok && below {
				built[checker] = `{"name":"` + checker + `","tool":"golangci-lint","publisher":"house","licence":"MIT"}` + "\n"
			}
		}
		if len(built) > 0 {
			var rows string
			folders := map[string]string{}
			for _, checker := range slices.Sorted(maps.Keys(built)) {
				rows += built[checker]
				folders[checker+"/run.wasm"] = "built\n"
				// the fake opens a folder it was seeded with and no other
				w.Seed(builtCheckers+"/"+checker, map[string]string{"run.wasm": "built\n"})
			}
			files[path.Join(report.Dir, "checkers.jsonl")] = rows
			w.Seed(builtCheckers, folders)
		}
	}
	book := report.Book
	// the release before this one, read from its folder, is of the book held last
	last := book
	if held, ok := heldLast.Load(w); ok {
		last = held.(model.Book)
	}
	heldLast.Store(w, book)
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		var file struct{ Name, Version string }
		if json.Unmarshal(data, &file) != nil || file.Name != last.Identity.Name {
			return model.Book{}, false
		}
		was := last
		was.Identity.Version = file.Version
		return was, true
	})
	// rulebook.json holds no kits
	if tested := book.Identity.Tested; tested != nil {
		tested.Kits = nil
	}
	mark, err := json.Marshal(map[string]any{"contract": 3, "name": book.Identity.Name, "version": book.Identity.Version})
	if err != nil {
		t.Fatal(err)
	}
	files[path.Join(report.Dir, format.RulebookFile)] = string(mark)
	w.Seed(string(root), files)
	var seed porttest.StoreSeed
	// a load hands the store rulebook.json as one line
	seed.HoldBook(string(mark)+"\n", format.LoadQueries(), book)
	w.SeedStore(seed)
	return book
}

// checkersAsk is planAsk with the built checkers given.
func checkersAsk(t *testing.T, root model.Root, releases coreapi.Releases) coreapi.ReleaseAsk {
	t.Helper()
	ask := planAsk(t, root, releases)
	ask.Inputs.CheckersDir = builtCheckers
	return ask
}
