package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// linkedWorld is the prove world with go.errors.1 bound to lint-a, which loads
// from node_modules, and go.errors.3 bound to lint-b, which loads from
// nowhere. installed are the packages below the root, and tested says whether
// the book has its tested set.
func linkedWorld(t *testing.T, installed map[string]string, tested bool) proveWorld {
	t.Helper()
	rules, files := twoBoundRules()
	at := strings.LastIndex(rules, "- tool: lint-a")
	rules = rules[:at] + strings.Replace(rules[at:], "lint-a", "lint-b", 1)
	set := "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n    - {name: lint-b, version: 2.5.0}\n  min_engine: 0.1.0\n"
	if !tested {
		set = ""
	}
	files["book/rulebook.yaml"] = bookIdentity + set
	for name, version := range installed {
		files["node_modules/"+name+"/package.json"] = `{"version": "` + version + `"}`
	}
	pw := newProveWorld(t, rules, files)
	pw.standin.Facts.ResolveFrom = new("node_modules")
	pw.standin.Facts.Wiring = &plugin.Wiring{Install: []string{"npm", "install", "lint-a@2.5.0", "typescript@6.0.3"}}
	b := porttest.NewStandinPlugin()
	b.Facts, b.OnPlan = pw.standin.Facts, pw.standin.OnPlan
	b.Facts.Tool, b.Facts.ResolveFrom, b.Facts.Wiring = "lint-b", nil, nil
	b.Facts.Preset = &plugin.ManifestPreset{Path: "standin-b.conf", Mark: true}
	preset := b.OnPreset
	b.OnPreset = func(in plugin.PresetRequest) (plugin.PresetResponse, error) {
		out, err := preset(in)
		for i := range out.Files {
			out.Files[i].Path = "standin-b.conf"
		}
		return out, err
	}
	b.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-b", Versions: ">=2.0.0 <3.0.0", VersionArgv: []string{"--version"}}}}
	b.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if in.For != plugin.ForRun {
			return pw.standin.OnPlan(in)
		}
		return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "lint-b", Argv: in.Fixtures}}}}, nil
	}
	ref := model.PluginRef{Name: "standin-lint-b", Version: "1.0.0"}
	pw.w.PluginsOf().Install(string(pw.root), ref, b)
	pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{
		{Name: "standin-lint-a", Version: "1.0.0"}: {Locked: proveBundle}, ref: {Locked: proveBundle},
	})
	pw.w.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "2.5.0"})
	pw.w.SeedStep("lint-b", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	return pw
}

// named is the ask with the level given by name.
func named(root model.Root, apply bool) coreapi.ProveAsk {
	ask := proveAsk(root, apply)
	ask.LevelNamed = true
	return ask
}

// TestProveLeavesOutOnlyTheToolWhosePackagesAreNotAsPinned: one tool's missing
// or other package never ends the other tool's proof, with a tested set and
// without one, held to the other tool's rule, and on a dry run.
func TestProveLeavesOutOnlyTheToolWhosePackagesAreNotAsPinned(t *testing.T) {
	t.Parallel()
	for name, installed := range map[string]map[string]string{
		"missing": {"lint-a": "2.5.0"},
		"another": {"lint-a": "2.5.0", "typescript": "5.9.0"},
	} {
		for _, tested := range []bool{true, false} {
			pw := linkedWorld(t, installed, tested)
			got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
			if err != nil {
				t.Fatalf("%s, tested %v: %v", name, tested, err)
			}
			if r, ok := cellOf(got.Cells, "go.errors.3"); !ok || r == model.TruthNotRun {
				t.Errorf("%s, tested %v: the other tool's cell is %q, %v", name, tested, r, ok)
			}
			if _, ok := cellOf(got.Cells, "go.errors.1"); ok || got.Word != model.Findings ||
				!slices.Contains(got.Unserved, "lint-a") || !strings.Contains(got.Missing["lint-a"], "typescript") {
				t.Errorf("%s, tested %v: got %+v, want lint-a left out by name and findings", name, tested, got)
			}
			// A world of its own for each dry run: the fake clock stands still,
			// and a read run is named by it.
			pw = linkedWorld(t, installed, tested)
			held := named(pw.root, false)
			held.Only = []string{"go.errors.3"}
			dry, err := coreapi.Prove(t.Context(), pw.ports, held)
			if err != nil || len(dry.Unserved) != 0 {
				t.Errorf("%s, tested %v: held to the other tool's rule: %v, %v", name, tested, dry.Unserved, err)
			}
			pw = linkedWorld(t, installed, tested)
			if dry, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, false)); err != nil || dry.Current || !slices.Contains(dry.Unserved, "lint-a") {
				t.Errorf("%s, tested %v: the dry run: %+v, %v", name, tested, dry, err)
			}
		}
	}
}

// TestProveRunsALinkedToolOnlyAtALevelTheAskNames: with no level given, a tool
// that loads from the project starts nothing, the other is proven and the run
// does not end done; with the level given by name it runs; the sandboxed level
// is never taken without it.
func TestProveRunsALinkedToolOnlyAtALevelTheAskNames(t *testing.T) {
	t.Parallel()
	installed := map[string]string{"lint-a": "2.5.0", "typescript": "6.0.3"}
	pw := linkedWorld(t, installed, true)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	for _, pr := range pw.w.Prepared {
		if pr.Resolve != (model.Link{}) {
			t.Errorf("a folder was prepared with %+v, want nothing linked", pr.Resolve)
		}
	}
	want := []coreapi.ProveLink{{Tool: "lint-a", Folder: "node_modules", Unnamed: true}}
	_, ran := cellOf(got.Cells, "go.errors.1")
	_, other := cellOf(got.Cells, "go.errors.3")
	if ran || !other || got.Word != model.Findings || !slices.Equal(got.Linked, want) {
		t.Errorf("got %+v, want go.errors.3 proven alone, lint-a named and findings", got)
	}
	pw = linkedWorld(t, installed, true)
	got, err = coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	want[0].Unnamed = false
	if len(got.Cells) != 2 || !slices.Equal(got.Linked, want) {
		t.Errorf("with the level named got %+v, want two cells and the folder named", got)
	}
}

// TestProveNamesTheToolWhoseFolderNothingKeys: a manifest with resolve_from
// whose install line pins nothing, or leaves a part for gragas to fill, is a
// tool left out with why, not a run ended on a text that names nothing.
func TestProveNamesTheToolWhoseFolderNothingKeys(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		install []string
		want    string
	}{
		"no wiring":           {nil, "pins no package"},
		"no pin":              {[]string{"npm", "install", "lint-a"}, "pins no package"},
		"a scoped name alone": {[]string{"npm", "install", "@lint/core"}, "@lint/core with no version"},
		"parts left to fill":  {[]string{"npm", "install", "{source}@{version}"}, "{source}@{version} is for gragas to fill"},
	} {
		pw := linkedWorld(t, nil, true)
		pw.standin.Facts.Wiring = nil
		if c.install != nil {
			pw.standin.Facts.Wiring = &plugin.Wiring{Install: c.install}
		}
		got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if _, other := cellOf(got.Cells, "go.errors.3"); !other || !strings.Contains(got.Missing["lint-a"], c.want) {
			t.Errorf("%s: got %+v, want lint-a left out saying %q", name, got, c.want)
		}
	}
}

// TestProveKeepsTheCellsOfAToolItDoesNotRun: an apply with no level given
// leaves the cell an earlier sandboxed run proved for the linked tool as it
// was, says that it stands, and does not end done.
func TestProveKeepsTheCellsOfAToolItDoesNotRun(t *testing.T) {
	t.Parallel()
	pw := linkedWorld(t, map[string]string{"lint-a": "2.5.0", "typescript": "6.0.3"}, true)
	ask := named(pw.root, true)
	ask.Level = model.Sandboxed
	first, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	before, ran := cellOf(first.Cells, "go.errors.1")
	if !ran || before == model.TruthNotRun {
		t.Fatalf("the sandboxed run left go.errors.1 as %q, %v: %+v", before, ran, first)
	}
	bare := proveAsk(pw.root, true)
	bare.Run, bare.Force = "prove-bare", true
	got, err := coreapi.Prove(t.Context(), pw.ports, bare)
	if err != nil {
		t.Fatal(err)
	}
	want := []coreapi.ProveLink{{Tool: "lint-a", Folder: "node_modules", Unnamed: true, Stands: true}}
	after, kept := cellOf(got.Cells, "go.errors.1")
	if !kept || after != before || got.Word != model.Findings || !slices.Equal(got.Linked, want) {
		t.Errorf("got %q, %v of %+v, want the cell as it was, lint-a named as standing and findings", after, kept, got)
	}
}

// TestProveSaysNoResultStandsWhereNoneWasFound: a cell that says "not run" is
// kept, and the tool is not said to have results of an earlier run.
func TestProveSaysNoResultStandsWhereNoneWasFound(t *testing.T) {
	t.Parallel()
	pw := linkedWorld(t, map[string]string{"lint-a": "2.5.0", "typescript": "6.0.3"}, true)
	first, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	cells := slices.Clone(first.Cells)
	for i := range cells {
		if cells[i].Tool == "lint-a" {
			cells[i].Result, cells[i].Reason = model.TruthNotRun, model.ReasonToolMissing
		}
	}
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: cells, TestedSet: &first.Proposal.Set})
	if err != nil {
		t.Fatal(err)
	}
	was, _ := pw.w.File(pw.root, first.File)
	ch, err := pw.ports.FileJournal.Begin(pw.root, "plant", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(ch.Replace(first.File, grid, digest.Hex([]byte(was))), ch.Done()); err != nil {
		t.Fatal(err)
	}
	bare := proveAsk(pw.root, true)
	bare.Run = "prove-bare"
	got, err := coreapi.Prove(t.Context(), pw.ports, bare)
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := cellOf(got.Cells, "go.errors.1"); !ok || r != model.TruthNotRun || len(got.Linked) != 1 || got.Linked[0].Stands {
		t.Errorf("got %q, %v, %+v, want the cell kept and nothing said to stand", r, ok, got.Linked)
	}
}
