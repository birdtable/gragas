package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoExplorerOfAJoinWithAPrivateRulebookIsMadeUnmarked: the explorer of
// several rulebooks holds each release's own files, so none is made of a
// private one where the pin does not say private, in either order.
//
// Planted failure: a join takes its own way to the page before anybody asks
// whether a text is held back.
func TestNoExplorerOfAJoinWithAPrivateRulebookIsMadeUnmarked(t *testing.T) {
	t.Parallel()
	for private, name := range []string{"fixture-parent", "second"} {
		for _, marked := range []bool{false, true} {
			first := followedBook(t)
			first.Identity.Private = private == 0
			tree, _ := parentRelease(bookText(t, first))
			w, _, f := projectInitWorldOf(t, tree, "")
			root := w.Seed("repo", gitDir())
			second := secondBook(t)
			second.Identity.Private = private == 1
			more, _ := parentRelease(bookText(t, second))
			hash := w.SeedAnnotatedRelease(secondFrom, "v1.0.0", "second", more)
			w.CommitTip(secondFrom, "README.md", "a rulebook\n")
			f.More = []coreapi.FurtherRulebook{{Rulebook: "second", Source: secondFrom, Version: "1.0.0", ContentHash: hash}}
			f.Parts = []string{"base", "std"}
			if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("init %+v %v", done.Refusal, done.Cause)
			}
			if marked {
				held := map[string]string{}
				for _, file := range filesOf(t, w, root) {
					held[file], _ = w.File(root, file)
				}
				held[pinFile] = strings.Replace(held[pinFile], "{", `{"private":true,`, 1)
				w.Seed("repo", held)
			}
			w.SeedRepo(root, porttest.Repo{Index: map[string]string{}, Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
			before := len(filesOf(t, w, root))
			_, err := coreapi.ExplorerExport(t.Context(), w.Ports(), model.ExplorerRequest{Here: root, PinFile: pinFile, Pinned: true, Packaging: "standalone"},
				coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}, w.Ports().Schema, nil)
			written := len(filesOf(t, w, root)) - before
			refused := err != nil && strings.Contains(err.Error(), "the rulebook "+name+" is private")
			// a marked pin gets past the refusal: these stand-in releases hold no
			// page queries, so no page is made past it either
			if refused == marked || !marked && written != 0 {
				t.Errorf("%s private, marked %v: %d files written, %v", name, marked, written, err)
			}
		}
	}
}
