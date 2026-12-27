package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEveryNpmLineOfAProjectKeepsTheWaiver: where one line waives npm's peer
// check, every npm line of the project does, the ones before it too, and the
// sentence stays under that one alone. Another manager's lines, and those of a
// project where none waives, are as the manifests give them.
// Planted failure: npm refuses the line beside the waived one.
func TestEveryNpmLineOfAProjectKeepsTheWaiver(t *testing.T) {
	t.Parallel()
	install := func(tool string, words ...string) plugin.Tool {
		return plugin.Tool{Tool: tool, Wiring: &plugin.Wiring{Install: words}}
	}
	plain := map[string]plugin.Tool{
		"alpha": install("alpha", "npm", "install", "--save-dev", "a@1.0.0"),
		"mid":   install("mid", "npm", "install", "--save-dev", "m@1.0.0"),
		"zeta":  install("zeta", "npm", "i", "z@1.0.0"),
		"gopkg": install("gopkg", "go", "get", "-tool", "example.test/lint@v1.0.0"),
	}
	waiving := maps.Clone(plain)
	waiving["mid"] = install("mid", "npm", "install", "--save-dev", "--legacy-peer-deps", "m@1.0.0")
	const gopkg = "line<go get -tool example.test/lint@v1.0.0>"
	for name, c := range map[string]struct {
		lock     string
		released map[string]plugin.Tool
		want     []string
	}{
		"npm, one waives": {"package-lock.json", waiving, []string{
			"line<npm install --legacy-peer-deps --save-dev a@1.0.0>", gopkg,
			"line<npm install --save-dev --legacy-peer-deps m@1.0.0>", "line<npm i --legacy-peer-deps z@1.0.0>"}},
		"npm, none waives": {"package-lock.json", plain, []string{
			"line<npm install --save-dev a@1.0.0>", gopkg, "line<npm install --save-dev m@1.0.0>", "line<npm i z@1.0.0>"}},
		"pnpm": {"pnpm-lock.yaml", waiving, []string{
			"line<pnpm add --save-dev a@1.0.0>", gopkg, "line<pnpm add --save-dev m@1.0.0>", "line<pnpm add z@1.0.0>"}},
		"yarn": {"yarn.lock", waiving, []string{
			"line<yarn add --dev a@1.0.0>", gopkg, "", "line<yarn add z@1.0.0>"}},
	} {
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", map[string]string{c.lock: "{}"}), Tools: []string{"alpha", "gopkg", "mid", "zeta"},
			Released: c.released, Line: markedLine,
		})
		if err != nil {
			t.Fatal(err)
		}
		var installs []string
		for _, l := range got.Lines {
			if l.Kind != model.WiringInstall {
				continue
			}
			text := l.Text
			if name == "yarn" && l.Tool == "mid" { // no line for it: said by hand, as before
				text = ""
			}
			installs = append(installs, text)
		}
		if !slices.Equal(installs, c.want) {
			t.Errorf("%s: %q, want %q", name, installs, c.want)
		}
		for _, l := range got.Lines {
			has := l.Kind == model.WiringInstall && strings.Contains(l.Where, "needs --legacy-peer-deps too")
			if has != (name == "npm, one waives" && l.Tool == "mid") {
				t.Errorf("%s: the sentence under %s: %v", name, l.Tool, has)
			}
		}
	}
}

// TestAMovesNewLinesKeepTheWaiverOfAToolTheProjectHas: a move of the parts prints
// the new tools' lines alone, and they carry the waiver of a tool the project
// was set up with, whose line is not printed again.
// Planted failure: the new line is printed without it, and npm refuses it.
func TestAMovesNewLinesKeepTheWaiverOfAToolTheProjectHas(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	book := followedBook(t)
	for id, tool := range map[string]string{"base.own.1": "standin", "std.own.1": "other"} {
		own := book.Rules[0]
		own.ID, own.Bindings = model.RuleID(id), slices.Clone(own.Bindings)
		own.Bindings[0].Tool = tool
		book.Rules = append(book.Rules, own)
	}
	tree[format.RulebookFile] = releaseJSON(bookText(t, book))
	w, _, f := placingWorld(t, tree)
	root := w.Seed("proj", map[string]string{"package-lock.json": "{}"})
	hosted(w, root)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	f.Parts = []string{"base"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	f.Parts, f.Moves = []string{"base", "std"}, true
	ask := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{Root: root, Line: markedLine})
	install := func(words ...string) plugin.Tool { return plugin.Tool{Wiring: &plugin.Wiring{Install: words}} }
	ask.Released = map[string]plugin.Tool{
		"standin": install("npm", "install", "--legacy-peer-deps", "s@1.0.0"),
		"other":   install("npm", "install", "o@1.0.0"),
	}
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatal(err)
	}
	var installs []string
	for _, l := range got.Lines {
		if l.Kind == model.WiringInstall {
			installs = append(installs, l.Text)
		}
	}
	if want := []string{"line<npm install --legacy-peer-deps o@1.0.0>"}; !slices.Equal(installs, want) {
		t.Errorf("tools %q: %q, want %q", ask.Tools, installs, want)
	}
}
