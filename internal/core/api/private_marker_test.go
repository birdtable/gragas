package coreapi_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const marker = "ZQXMARK"

// markedBook is followedBook as a private rulebook with marker in its texts.
func markedBook(t *testing.T) model.Book {
	t.Helper()
	book := followedBook(t)
	book.Identity.Private = true
	said := marker + " says this"
	for i := range book.Rules {
		r := &book.Rules[i]
		r.Statement = said
		r.Reasoning = &model.Reasoning{Definition: said, Pros: []string{said}, Cons: []string{said}}
		for j := range r.Exemptions {
			r.Exemptions[j].Reason = said
		}
		for j := range r.Sources {
			r.Sources[j].Where, r.Sources[j].Says = said, said
		}
		for j := range r.Bindings {
			r.Bindings[j].Reason, r.Bindings[j].Misses, r.Bindings[j].Remedy = said, said, said
		}
		// two review questions of one tool and target, which read the same once
		// they are held
		for _, asks := range []string{said + "?", said + " too?"} {
			r.Bindings = append(r.Bindings, model.Binding{Tool: "review", Target: model.TargetSource, Rung: model.MaxRung, Key: asks,
				NoTool: said, Owner: &model.BindingOwner{What: said}})
		}
	}
	for i := range book.Terms {
		book.Terms[i].Definition = said
	}
	for i := range book.Sources {
		book.Sources[i].Title, book.Sources[i].Attribution = said, said
	}
	for i := range book.Decisions {
		book.Decisions[i].Title = said
	}
	return book
}

// printed is all of v: what --json holds and what a text renderer can reach.
func printed(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data) + fmt.Sprintf("%+v", v)
}

func TestAPrivateRulebooksTextsAreInNothingGragasWritesOrPrints(t *testing.T) {
	t.Parallel()
	for _, kind := range []struct{ private, marked bool }{{private: true}, {private: true, marked: true}, {}} {
		marked := kind.marked
		privateBaseExplained(t, kind.private, marked)
		privateLockChecked(t, kind.private, marked)
		book := markedBook(t)
		book.Identity.Private = kind.private
		if len(book.Rules) == 0 {
			t.Fatal("the stand-in book holds no rule")
		}
		w, root, f := projectInitWorld(t, bookText(t, book))
		w.Seed("proj", map[string]string{".git": "gitdir: elsewhere\n"})
		// check reads the tables no stand-in release holds, which are empty
		w.SeedStore(porttest.StoreSeed{Others: func(string) model.StoreRows { return model.StoreRows{} }})
		f.Parts = append(f.Parts, "std")
		c := newProjectInit(t, w, root, f, true)
		plan, _ := c.Preview(t.Context())
		applied := c.Apply(t.Context(), "")
		if applied.Word != model.Done {
			t.Fatalf("init = %+v", applied)
		}
		if marked {
			held := map[string]string{}
			for _, file := range filesOf(t, w, root) {
				held[file], _ = w.File(root, file)
			}
			held[pinFile] = strings.Replace(held[pinFile], "{", `{"private":true,`, 1)
			w.Seed("proj", held)
		}
		w.SeedRepo(root, porttest.Repo{Index: map[string]string{}, Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
		ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0",
			Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json", Manifest: upManifest},
			Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
			Readers:  coreapi.Readers{Words: coreapi.ShippedWords()}}
		said := map[string]string{"init plan": printed(t, plan), "init outcome": printed(t, applied)}
		for _, file := range filesOf(t, w, root) {
			said["file "+file], _ = w.File(root, file)
		}
		checked, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
		said["check"] = printed(t, coreapi.ProjectDocOf(checked, checked.Word())) + printed(t, checked) + fmt.Sprint(err)
		var ids []string
		for _, r := range book.Rules {
			ids = append(ids, string(r.ID))
		}
		explained, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, ids[:1], ask)
		if err != nil {
			t.Errorf("explain: %v", err)
		}
		said["explain"] = printed(t, explained) + fmt.Sprint(err)
		at, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, []string{"main.go"}, ask)
		if err != nil {
			t.Errorf("explain a path: %v", err)
		}
		said["explain path"] = printed(t, at) + fmt.Sprint(err)
		queried, err := coreapi.QueryProject(t.Context(), w.Ports(), string(root), pinFile, model.QueryAsk{}, ask)
		said["query"] = printed(t, queried) + fmt.Sprint(err)
		// a query reads the release's tables, which hold the texts as written
		if refused := err != nil && strings.Contains(err.Error(), "is private"); refused != (kind.private && !marked) {
			t.Errorf("a pin marked %v: query = %v", marked, err)
		}
		// an export writes the release's tables and files, so none is made
		refusedAsPrivate := func(err error) bool { return err != nil && strings.Contains(err.Error(), "is private") }
		_, err = coreapi.DocsExport(t.Context(), w.Ports(), model.DocsRequest{Here: root, Pinned: true, PinFile: pinFile}, ask.Releases, w.Ports().Schema, nil)
		said["docs export"] = fmt.Sprint(err)
		if refusedAsPrivate(err) != (kind.private && !marked) {
			t.Errorf("a pin marked %v: docs export = %v", marked, err)
		}
		_, err = coreapi.ExplorerExport(t.Context(), w.Ports(), model.ExplorerRequest{Here: root, PinFile: pinFile, Pinned: true, Packaging: "standalone"}, ask.Releases, w.Ports().Schema, nil)
		said["explorer export"] = fmt.Sprint(err)
		if refusedAsPrivate(err) != (kind.private && !marked) {
			t.Errorf("a pin marked %v: explorer export = %v", marked, err)
		}
		status, err := coreapi.StatusAt(t.Context(), w.Ports(), string(root), pinFile, coreapi.StatusAsk{
			Engine: "v1.0.0", Files: ask.Files, Releases: ask.Releases, Readers: ask.Readers, Contracts: w.Ports().Schema})
		said["status"] = printed(t, status) + fmt.Sprint(err)
		journal, err := coreapi.JournalList(t.Context(), w.Ports(), root)
		said["journal"] = printed(t, journal) + fmt.Sprint(err)
		var holding []string
		for name, text := range said {
			if strings.Contains(text, marker) {
				holding = append(holding, name)
			}
		}
		switch {
		case !kind.private:
			// the control: the search finds the texts where they are written
			t.Log("public: ", slices.Sorted(maps.Keys(said)), holding)
			// The other places hold no text of any rulebook: init writes none
			// into its plan, its outcome or a file of the project here, the
			// journal holds runs and paths, and no export is made.
			for _, at := range []string{"check", "explain", "explain path", "status"} {
				if !slices.Contains(holding, at) {
					t.Errorf("a public rulebook: %s holds no text: %.400s", at, said[at])
				}
			}
		case !marked && len(holding) > 0:
			t.Errorf("a project not marked private: the texts are in %v", holding)
			for _, name := range holding {
				at := strings.Index(said[name], marker)
				t.Log(name, ": ", said[name][max(0, at-200):min(len(said[name]), at+80)])
			}
		case marked && !strings.Contains(said["explain"], marker):
			t.Errorf("a project marked private: explain holds no text: %.400s", said["explain"])
		}
	}
}
