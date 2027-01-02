package coreapi_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitTakesAReleaseThatShipsNoFileForAToolItHoldsNoEntryOf: the one rule of
// a tool is proposed, so the release ships no file for it. init ends well with
// what the plugin builds, a file with the tool's defaults or none, and check
// finds nothing in what init wrote.
//
// Risk: a project can't be made on such a release, for a file nobody lost.
func TestInitTakesAReleaseThatShipsNoFileForAToolItHoldsNoEntryOf(t *testing.T) {
	t.Parallel()
	const defaults = "the tool's own defaults\n"
	for name, built := range map[string]string{"a file with the defaults": defaults, "no file": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := followedBook(t)
			book.Rules = slices.Clone(book.Rules)
			book.Rules[1].Status = model.Proposed
			book.Rules[1].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "a", Value: true, Severity: model.SeverityError}}
			tree, _ := parentRelease(bookText(t, book))
			shipsPlugin(t, tree, "standin", places, append(mergesOwn(), `"inputs": ["standin.conf"]`, `"inputs": []`)...)
			w, root, f := projectInitWorldOf(t, tree, "")
			approvesShipped(w, tree)
			w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
			w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
			w.Seed(string(root), gitDir())
			p := reads(w, root)
			p.Facts.Build.Inputs = nil
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
				if built == "" {
					return plugin.BuildResponse{Files: []plugin.BuiltFile{}}, nil
				}
				return builtConf(built), nil
			}
			f.Parts = []string{"base", "std"}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("init ends %s: %s %v", out.Word, said(out.Refusal), out.Cause)
			}
			placedIs(t, w, root, built)
			checkFindsNothing(t, w, root)
		})
	}
}

// placedIs holds the file placed for standin in root to text, "" for none.
func placedIs(t *testing.T, w *porttest.World, root model.Root, text string) {
	t.Helper()
	if got, there := w.File(root, placedAt); got != text || there != (text != "") {
		t.Errorf("%s holds %q, %t; want %q", placedAt, got, there, text)
	}
}
