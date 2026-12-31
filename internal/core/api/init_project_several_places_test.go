package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// bothFillViews has each release w reads declare the place views, and its
// second rule fill from it.
func bothFillViews(w *porttest.World) {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		if !ok {
			return book, ok
		}
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
		book.Rules[1].Bindings = append(book.Rules[1].Bindings, model.Binding{
			Tool: "other-lint", Target: "source", Key: "deny", Severity: "error", Rung: 1, RunPoint: "commit",
			Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"},
		})
		return book, ok
	})
}

// TestInitPlacesFillEveryRulebookOfSeveral: the places a project of several
// rulebooks names, at its set up and over its pin, are written once, in the
// first entry, fill the rules of every rulebook, and the plan says which
// rulebooks ask for each. Risk: a rule of a later rulebook waits for a place
// the project named, or a person names it for one rulebook and not the other.
func TestInitPlacesFillEveryRulebookOfSeveral(t *testing.T) {
	t.Parallel()
	named := map[string]any{"views": []any{"a/**"}}
	const asked = "views (asked by fixture-parent, second)"
	t.Run("at the set up", func(t *testing.T) {
		t.Parallel()
		w, root, f := twoRulebooks(t)
		bothFillViews(w)
		f.Places = named
		change := newProjectInit(t, w, root, f, true)
		shown, ok := change.Preview(t.Context())
		if !ok {
			t.Fatalf("no plan was made, %s: %s", shown.Word, said(shown.Refusal))
		}
		places := sectionOf(shown.Plan, "places")
		if !strings.Contains(places, asked+": a/**") || strings.Contains(places, "waits for") {
			t.Errorf("the plan says of the places\n%s", places)
		}
		if out := change.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the yes ended %+v, %v", out.Refusal, out.Cause)
		}
		placesInTheFirstEntry(t, w, root)
	})
	t.Run("over a pin that is there", func(t *testing.T) {
		t.Parallel()
		w, root, f := twoRulebooks(t)
		bothFillViews(w)
		change := newProjectInit(t, w, root, f, true)
		shown, ok := change.Preview(t.Context())
		if !ok {
			t.Fatalf("no plan was made, %s: %s", shown.Word, said(shown.Refusal))
		}
		places := sectionOf(shown.Plan, "places")
		for _, want := range []string{"not named: " + asked, "std.errors.2 waits for views", "second:std.errors.2 waits for views"} {
			if !strings.Contains(places, want) {
				t.Errorf("the plan says of the places\n%s\nand not %q", places, want)
			}
		}
		if out := change.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the yes ended %+v, %v", out.Refusal, out.Cause)
		}
		w.SeedRepo(root, porttest.Repo{})
		ask := coreapi.ProjectAsk{Files: coreapi.ProjectNames{Lock: ".gragas/lock.json", State: stateFile}, Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}}
		place := func(named map[string]any) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PlacesProject(t.Context(), w.Ports(),
				model.ChangeAsk{Command: "gragas init", Applies: "gragas init --apply", Who: testWho, Run: "run-9"},
				coreapi.PlacesAsk{Start: string(root), PinFile: ".gragas/pin.json", Project: ask, Named: named})
		}
		wrong, r, err := place(map[string]any{"tools": []any{"a/**"}})
		if wrong != nil {
			if out, ok := wrong.Preview(t.Context()); ok || !strings.Contains(said(out.Refusal), "tools") {
				t.Errorf("a place no rulebook asks for is planned: %s", said(out.Refusal))
			}
		} else if !strings.Contains(said(r)+errText(err), "tools") {
			t.Errorf("a place no rulebook asks for: %s, %v", said(r), err)
		}
		ch, r, err := place(named)
		if ch == nil || r != nil || err != nil {
			t.Fatalf("places: %s, %v", said(r), err)
		}
		shown, ok = ch.Preview(t.Context())
		if !ok {
			t.Fatalf("no plan was made, %s: %s", shown.Word, said(shown.Refusal))
		}
		places = sectionOf(shown.Plan, "places")
		for _, want := range []string{asked + ": a/**", "std.errors.2 waits no more", "second:std.errors.2 waits no more"} {
			if !strings.Contains(places, want) {
				t.Errorf("the plan says of the places\n%s\nand not %q", places, want)
			}
		}
		if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the yes ended %+v, %v", out.Refusal, out.Cause)
		}
		placesInTheFirstEntry(t, w, root)
		text, _ := w.File(root, project.LockPath)
		if lock, err := project.ReadLockRecord(project.LockPath, []byte(text)); err != nil || len(lock.Rulebooks) != 2 {
			t.Errorf("the lock holds %s, %v", text, err)
		}
	})
}

// placesInTheFirstEntry holds the pin at root to two entries, the places in the
// first.
func placesInTheFirstEntry(t *testing.T, w *porttest.World, root model.Root) {
	t.Helper()
	text, _ := w.File(root, ".gragas/pin.json")
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(text))
	if err != nil || len(pin.More) != 1 || pin.Places["views"] == nil || pin.More[0].Places != nil {
		t.Errorf("the pin holds %s, %v", text, err)
	}
}
