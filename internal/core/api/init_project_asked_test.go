package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestInitsDocumentHoldsTheLinesABuildAsksFor. Risk: a program that follows the
// document leaves out a line only the text says, and the tool then finds no config.
func TestInitsDocumentHoldsTheLinesABuildAsksFor(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	root := w.Seed("/repo", map[string]string{".git": "gitdir: elsewhere\n"})
	p := joins(w, root)
	build := p.OnBuild
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		got, err := build(in)
		got.Lines = []plugin.AddLine{{File: "app.config.mjs", Form: plugin.LineFormModule, Target: "./" + placedAt}}
		return got, err
	}
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ch, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "c", Who: "w"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("apply: %q, %+v", out.Word, out.Refusal)
	}
	var got []string
	for _, l := range ch.OneWayIn(model.ProjectWiring{}).Lines {
		got = append(got, string(l.Kind)+" "+string(l.Place.How)+" "+l.Text)
	}
	want := []string{
		`import import import gragas from "./` + placedAt + `";`,
		"import exported ...gragas,",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the document's lines are %q, want %q", got, want)
	}
	// said once, with the other things to add
	if slices.ContainsFunc(ch.Notes(), func(n string) bool { return strings.Contains(n, "needs a line") }) {
		t.Errorf("the plan says the lines apart too: %q", ch.Notes())
	}
}
