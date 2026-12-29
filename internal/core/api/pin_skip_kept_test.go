package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// heldSkip is a skip member as a person writes one, before the pin's tags.
const heldSkip = `"skip":[{"reason":"held for the move","rule":"go.a.1"}],`

func withSkip(t *testing.T, pin string) string {
	t.Helper()
	out := strings.Replace(pin, `"tags":`, heldSkip+`"tags":`, 1)
	if out == pin {
		t.Fatalf("the pin holds no tags to write the skip before:\n%s", pin)
	}
	return out
}

// TestAWriterOfThePinKeepsItsSkip: each command that rewrites the pin leaves a
// skip in it byte for byte. Risk: a yes to a publisher, or an upgrade, turns a
// skipped rule back on with nobody told.
func TestAWriterOfThePinKeepsItsSkip(t *testing.T) {
	t.Parallel()
	birch := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	kept := func(t *testing.T, out coreapi.Outcome, pin string) {
		t.Helper()
		if out.Word != model.Done || out.Nothing {
			t.Fatalf("it ended %+v, want done", out)
		}
		if !strings.Contains(pin, heldSkip) {
			t.Errorf("the pin lost its skip:\n%s", pin)
		}
	}
	t.Run("a yes alone", func(t *testing.T) {
		t.Parallel()
		w, root := setUp(t, birch)
		files := heldFiles(t, w, root)
		files[pinFile], files[".git"] = withSkip(t, files[pinFile]), "gitdir: elsewhere\n"
		root = w.Seed(string(root), files)
		out := yesIn(w, root, 1, "", "birch").Apply(t.Context(), "")
		pin, _ := w.File(root, pinFile)
		kept(t, out, pin)
	})
	t.Run("init on a pin with no lock", func(t *testing.T) {
		t.Parallel()
		w, root, f := initTaking(t, []string{"birch"}, birch)
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the project was not set up: %+v", out)
		}
		files := heldFiles(t, w, root)
		files[pinFile] = withSkip(t, strings.Replace(files[pinFile], publishersNamed(files[pinFile]), "", 1))
		files[".git"] = "gitdir: elsewhere\n"
		delete(files, lockPath)
		root = w.Seed(string(root), files)
		out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		pin, _ := w.File(root, pinFile)
		kept(t, out, pin)
	})
	t.Run("the places", func(t *testing.T) {
		t.Parallel()
		w, root, f := initTaking(t, []string{"birch"}, birch)
		declareViews(w)
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the project was not set up: %+v", out)
		}
		files := heldFiles(t, w, root)
		files[pinFile], files[".git"] = withSkip(t, files[pinFile]), "gitdir: elsewhere\n"
		root = w.Seed(string(root), files)
		ask := coreapi.ProjectAsk{Files: coreapi.ProjectNames{Lock: lockPath, State: stateFile}, Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}}
		ch, r, err := coreapi.PlacesProject(t.Context(), w.Ports(),
			model.ChangeAsk{Command: "gragas init", Applies: "gragas init --apply", Who: testWho, Run: "run-9"},
			coreapi.PlacesAsk{Start: string(root), PinFile: pinFile, Project: ask, Named: map[string]any{"views": []any{"a/**"}}})
		if r != nil || err != nil {
			t.Fatalf("got %s, %v; want a plan", said(r), err)
		}
		out := ch.Apply(t.Context(), "")
		pin, _ := w.File(root, pinFile)
		kept(t, out, pin)
	})
	t.Run("an upgrade", func(t *testing.T) {
		t.Parallel()
		u := codeMove{now: []bookCheck{birch}, given: []string{"birch"}}.project(t)
		u.files[pinFile] = withSkip(t, u.files[pinFile])
		w := upWorld(t, u)
		ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(),
			model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
			coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Publishers: []string{"birch"}, Project: u.asked(w)})
		if r != nil || err != nil {
			t.Fatalf("got %s, %v; want a plan", said(r), err)
		}
		out := ch.Apply(t.Context(), "")
		pin, _ := w.File(upRepo, pinFile)
		kept(t, out, pin)
	})
}
