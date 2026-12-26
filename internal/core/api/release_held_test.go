package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

var errNoStore = errors.New("no store")

// TestCheckReadsAPinnedTableReleaseAsItWasWalked: a table file of a pinned
// release that changes, comes or goes after the walk is refused by check, by
// name, before the tables are loaded. A rulebook folder of the repository has
// no walk and is read as it is.
//
// Risk: check judges a project by a file the fingerprint does not cover.
// Planted: pinnedBook without heldTree loads all three.
func TestCheckReadsAPinnedTableReleaseAsItWasWalked(t *testing.T) {
	t.Parallel()
	const table = `{"contract":3,"name":"example","version":"1.1.0"}` + "\n"
	for name, c := range map[string]struct {
		folder bool
		alter  func(files map[string]string)
		says   string
	}{
		"a table changed":     {alter: func(f map[string]string) { f["lang/go/rules/style.jsonl"] = "{" }, says: "lang/go/rules/style.jsonl changed after"},
		"a table added":       {alter: func(f map[string]string) { f["exemptions.jsonl"] = "{}\n" }, says: "exemptions.jsonl was put in"},
		"a table gone":        {alter: func(f map[string]string) { delete(f, "lang/go/rules/style.jsonl") }, says: "lang/go/rules/style.jsonl is gone since"},
		"a repository folder": {folder: true, says: "no store"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, a, _ := pinnedProject(t, "1.1.0")
			w.SeedStore(porttest.StoreSeed{Fails: errNoStore})
			tables := map[string]string{release.RulebookTable: table, "lang/go/rules/style.jsonl": "{}\n"}
			book, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.1.0")
			if err != nil {
				t.Fatal(err)
			}
			w.Seed(string(book), tables)
			sum, err := w.Ports().Remote.Sum(t.Context(), book)
			if err != nil {
				t.Fatal(err)
			}
			project := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n",
				".gragas/pin.json": `{"format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"],"version":"1.1.0"}` + "\n"}
			if c.folder {
				project[".gragas/pin.json"] = `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n"
				for at, data := range tables {
					project["book/"+at] = data
				}
			}
			project[".gragas/lock.json"] = lockOfRelease("1.1.0", digest.Prefixed([]byte(table)), sum)
			w.SeedTag(bookFrom, "v1.1.0", strings.Repeat("ab", 20), porttest.TagMessage("example", "1.1.0", sum))
			w.Seed(string(root), project)
			p := w.Ports()
			if !c.folder {
				p.Remote = &altered{Remote: p.Remote, w: w.World, alter: c.alter, picks: func(r model.Root) bool { return r == book }}
			}
			_, err = coreapi.CheckProjectAt(t.Context(), p, string(root), ".gragas/pin.json", a)
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("err = %v, want it saying %q", err, c.says)
			}
			if coreapi.RefusedRelease(err) == c.folder {
				t.Errorf("RefusedRelease(%v) = %t, want %t", err, c.folder, !c.folder)
			}
		})
	}
}
