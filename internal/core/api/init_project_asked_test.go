package coreapi_test

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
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

// asksForALine has the stand-in's build answer one module's line beside what it
// builds.
func asksForALine(w *porttest.World, root model.Root) {
	p := joins(w, root)
	build := p.OnBuild
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		got, err := build(in)
		got.Lines = []plugin.AddLine{{File: "app.config.mjs", Form: plugin.LineFormModule, Target: "./" + placedAt}}
		return got, err
	}
}

// TestPresetAndUpgradeHoldTheLinesTheirNotesSay. Risk: a program that follows
// the document leaves out a line only the text says.
func TestPresetAndUpgradeHoldTheLinesTheirNotesSay(t *testing.T) {
	t.Parallel()
	const before, after = "the lines of 1.3.0\n", "the lines of 1.4.0\n"
	for name, plan := range map[string]func(t *testing.T) *coreapi.Change{
		"preset": func(t *testing.T) *coreapi.Change {
			t.Helper()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			u.files = map[string]string{upLock: presetHolds(t, u, placedText), placedAt: ""}
			w, root, _, change := presetIn(t, u)
			asksForALine(w, root)
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			return ch
		},
		"upgrade": func(t *testing.T) *coreapi.Change {
			t.Helper()
			u := movedPlaces(t, map[string]string{"1.3.0": before, "1.4.0": after}, before, before, "")
			w := upWorld(t, u)
			asksForALine(w, model.Root(upRepo))
			return planned(t, w, u)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ch := plan(t)
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("apply: %q, %+v", out.Word, out.Refusal)
			}
			var said, held []string
			for _, n := range ch.Notes() {
				if strings.Contains(n, "needs a line") {
					said = append(said, n)
				}
			}
			for _, l := range ch.Asked() {
				text := l.Text
				if l.Place.At != "" {
					text = strconv.Quote(text)
				}
				held = append(held, l.Tool+" needs a line, which gragas never writes: "+text+" goes in "+l.Where)
			}
			if len(held) != 2 || !slices.Equal(said, held) {
				t.Errorf("the notes say %q, and the document holds %q", said, held)
			}
		})
	}
}

// TestInitsDocumentHoldsTheLineOfEachPackage: init's document holds, after a
// tool's root CI line, the line for each package that has a config of the tool.
// Risk: a CI that follows every printed line never checks a package.
func TestInitsDocumentHoldsTheLineOfEachPackage(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "other", extending, `"needs": []`, `"needs": ["run-line-config"]`, `"warning": false, `,
		`"warning": false, "config": {"files": ["other.json"]}, "wiring": {"run_line": "other", "run_line_config": "other -p {config}"}, `)
	w, _, f := projectInitWorldOf(t, tree, "")
	f.Files.Manifest = ".gragas/manifest.json"
	f.Parts = []string{"std"}
	root := w.Seed("/repo", map[string]string{".git": "gitdir: elsewhere\n", "a/" + f.Files.Manifest: `{"format":1,"parts":["std"]}` + "\n", "a/other.json": "{}"})
	hosted(w, root)
	approvesShipped(w, tree)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ch, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "c", Who: "w"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("apply: %q, %+v %v", out.Word, out.Refusal, out.Cause)
	}
	var got []string
	for _, l := range ch.OneWayIn(model.ProjectWiring{Lines: []model.WiringLine{{Kind: model.WiringCI, Tool: "other", Text: "other"}}}).Lines {
		if l.Kind == model.WiringCI {
			got = append(got, l.Text)
		}
	}
	if want := []string{"other", "other -p a/other.json"}; !slices.Equal(got, want) {
		t.Errorf("the CI lines are %q, want %q", got, want)
	}
}

// TestPresetPrintsAPackagesLineBesideTheConfigItAsksFor: a package's line
// stands beside the line that asks for its config, with no root line, and one
// the CI has is left out; a path a line can't hold is said.
// Risk: somebody adds a package, follows what preset says, and no CI step
// ever checks it.
func TestPresetPrintsAPackagesLineBesideTheConfigItAsksFor(t *testing.T) {
	t.Parallel()
	const ci = "on: [push, pull_request]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: standin -p b/standin.json\n"
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	u.files = map[string]string{upLock: presetHolds(t, u, placedText), placedAt: "", ".github/workflows/ci.yml": ci}
	w, root, _, change := presetIn(t, u)
	assets := map[string]string{}
	for _, name := range []string{coreapi.CIWordsFile, coreapi.TiersFile, coreapi.SystemsTableFile} {
		data, err := os.ReadFile("../../host/assets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		assets[name] = string(data)
	}
	w.SeedAssets(assets)
	p := joins(w, root)
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.json"}}
	p.Facts.Wiring = &plugin.Wiring{RunLine: new("standin"), RunLineConfig: new("standin -p {config}")}
	build := p.OnBuild
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		got, err := build(in)
		for _, file := range []string{"standin.json", "a/standin.json", "b/standin.json", "c d/standin.json"} {
			got.Lines = append(got.Lines, plugin.AddLine{File: file, At: "/extends", Form: plugin.LineFormString,
				Target: strings.Repeat("../", strings.Count(file, "/")) + placedAt})
		}
		return got, err
	}
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("apply: %q, %+v %v", out.Word, out.Refusal, out.Cause)
	}
	var got []string
	for _, l := range ch.Asked() {
		if l.Kind == model.WiringCI {
			got = append(got, l.Text)
		}
	}
	if want := []string{"standin -p a/standin.json"}; !slices.Equal(got, want) {
		t.Errorf("the CI lines are %q, want %q", got, want)
	}
	notes := strings.Join(ch.Notes(), "\n")
	for _, want := range []string{`standin needs a line, which gragas never writes: "standin -p a/standin.json" goes in `,
		"no line was made for c d/standin.json, whose path"} {
		if !strings.Contains(notes, want) {
			t.Errorf("the notes lack %q:\n%s", want, notes)
		}
	}
}
