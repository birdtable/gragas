package coreapi_test

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// provedGrid is the grid an apply of prove writes over the prove world of
// rules and more: one run of every rule, or one run held to each rule only
// names, in turn. The last run is done.
func provedGrid(t *testing.T, rules []model.Rule, more map[string]string, only ...string) string {
	t.Helper()
	return gridProvedIn(t, newProveWorld(t, rules, more), only...)
}

// provedGridOf is provedGrid over a stated book.
func provedGridOf(t *testing.T, book model.Book, more map[string]string, only ...string) string {
	t.Helper()
	return gridProvedIn(t, newProveWorldOf(t, book, more), only...)
}

// gridProvedIn is the grid prove writes in pw.
func gridProvedIn(t *testing.T, pw proveWorld, only ...string) string {
	t.Helper()
	pw.steps.bad = "errors.go:1:wrap-errors:wrap the error\n"
	ask := proveAsk(pw.root, true)
	runs := [][]string{nil}
	if len(only) > 0 {
		runs = slices.Collect(slices.Chunk(only, 1))
	}
	var got coreapi.Proved
	first := ask.Run
	for i, held := range runs {
		// each run has a journal of its own
		ask.Run, ask.Only = first+strings.Repeat("-next", i), held
		var err error
		if got, err = coreapi.Prove(t.Context(), pw.ports, ask); err != nil {
			t.Fatal(err)
		}
	}
	if got.Word != model.Done {
		t.Fatalf("the grid to judge is %+v, want done", got)
	}
	return read(t, pw.w, pw.root, proveGrid)
}

// TestCheckSaysAProofIsOlderThanWhatItWasProvenOn: a grid prove wrote is
// clean on the same book and plugin, at any level, whether every rule was
// proven at once or each by name. A changed pair, plugin version, bundle or preset ends check on findings, naming the binding, though each cell still says
// pass. Risk: a pass proven on something else read as the book's.
func TestCheckSaysAProofIsOlderThanWhatItWasProvenOn(t *testing.T) {
	t.Parallel()
	rules, pairs := proveBookValue(twoBound), twoBoundPairs()
	grid := provedGridOf(t, rules, pairs)
	named := provedGridOf(t, rules, pairs, "go.errors.3", "go.errors.1")
	with := func(path, data string) map[string]string {
		more := map[string]string{proveGrid: grid}
		maps.Copy(more, pairs)
		if path != "" {
			more[path] = data
		}
		return more
	}
	same := newProveWorldOf(t, rules, with("", ""))
	byName := newProveWorldOf(t, rules, with(proveGrid, named))
	pair := newProveWorldOf(t, rules, with("book/pairs/go.errors.1/1/good.go", "package y\n"))
	version := newProveWorldVersionOf(t, "lint-a", "1.0.1", rules, with("", ""))
	bundle := newProveWorldOf(t, rules, with("", ""))
	bundle.w.SeedBundles(string(bundle.root), map[model.PluginRef]model.PluginBundle{{Name: "lint-a", Version: "1.0.0"}: {Locked: "sha256:" + model.Digest(strings.Repeat("c2", 32))}})
	preset := newProveWorldOf(t, rules, with("", ""))
	write := preset.standin.OnBuild
	preset.standin.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		out, err := write(in)
		for i := range out.Files {
			out.Files[i].Text += "# another line\n"
		}
		return out, err
	}
	for name, tc := range map[string]struct {
		pw    proveWorld
		stale bool
	}{
		"the same":       {same, false},
		"proved by name": {byName, false},
		"a pair":         {pair, true},
		"the plugin":     {version, true},
		"the bundle":     {bundle, true},
		"the preset":     {preset, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := proofCheck(t, tc.pw.w, tc.pw.root, true)
			if !tc.stale {
				if len(out.Proof) != 0 {
					t.Fatalf("proof findings %+v, want none", out.Proof)
				}
				return
			}
			// one changed pair ages both cells: they share the tool's folders
			if len(out.Proof) != 2 {
				t.Fatalf("proof findings %+v, want one a binding", out.Proof)
			}
			for _, f := range out.Proof {
				if f.Kind != model.GateProofNotRun || !strings.Contains(f.Msg, "older than what it was proven on") || f.Fix != "gragas prove --apply" {
					t.Errorf("finding %+v, want the binding's proof said to be old", f)
				}
			}
		})
	}
}

// TestCheckSaysAToolWhoseProofAgeItDidNotCompare: no plugin serves the tool
// the grid's cell is of, so check says once that it compared nothing for it,
// and finds nothing: silence would read as up to date.
func TestCheckSaysAToolWhoseProofAgeItDidNotCompare(t *testing.T) {
	t.Parallel()
	grid := provedGridOf(t, proveBookValue(), nil)
	pw := newProveWorldServingOf(t, "lint-b", proveBookValue(), map[string]string{proveGrid: grid})
	out := proofCheck(t, pw.w, pw.root, true)
	var said []string
	for _, u := range out.Unavailable {
		if strings.Contains(u.Name, "proof") {
			said = append(said, u.Name+": "+u.Reason)
		}
	}
	if len(out.Proof) != 0 || len(said) != 1 || !strings.Contains(said[0], "lint-a") || !strings.Contains(said[0], "not compared") {
		t.Fatalf("findings %+v, said %q; want no finding and lint-a said once as not compared", out.Proof, said)
	}
}

// TestAReleaseLeavesOutAProofMadeOnOtherInputs: a release of the book prove
// proved carries the cell; after its pair changed it carries none, in the
// bundle's grid and in the binding's proof, and lists the binding with why.
// Risk: a release that says proven of what was never run.
func TestAReleaseLeavesOutAProofMadeOnOtherInputs(t *testing.T) {
	t.Parallel()
	grid := provedGridOf(t, proveBookValue(), nil)
	for name, tc := range map[string]struct {
		good  string
		cells int
		told  bool
	}{
		"the same pair": {"package x\n", 1, false},
		"another pair":  {"package y\n", 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newProveWorldOf(t, proveBookValue(), map[string]string{proveGrid: grid, "book/pairs/go.errors.1/1/good.go": tc.good})
			got := releasePlanOf(t, pw)
			if len(got.Bundle.Grid.Cells) != tc.cells || len(got.Bundle.Proofs) != tc.cells {
				t.Errorf("the release holds %d cells and %d proofs, want %d of each", len(got.Bundle.Grid.Cells), len(got.Bundle.Proofs), tc.cells)
			}
			old := slices.ContainsFunc(got.Unproven, func(s string) bool {
				return strings.Contains(s, "go.errors.1") && strings.Contains(s, "lint-a 2.5.0, which is older than what it was proven on")
			})
			if old != tc.told {
				t.Errorf("unproven %q, want the old proof listed: %v", got.Unproven, tc.told)
			}
			if want := 1 - tc.cells; got.LeftOut != want {
				t.Errorf("left out %d results, want %d", got.LeftOut, want)
			}
		})
	}
}

// releasePlanOf is the plan of a release of pw's book.
func releasePlanOf(t *testing.T, pw proveWorld) coreapi.ReleasePlan {
	t.Helper()
	pw.w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
	assets := map[string]string{"release/actions.json": actionsTable(t)}
	for file, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", file)] = body
	}
	pw.w.SeedAssets(assets)
	// a release copies the plugin, so it is read as the lock holds it
	ref := model.PluginRef{Name: "lint-a", Version: "1.0.0"}
	pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle, Read: proveBundle}})
	keptAsTables(t, pw.w, pw.root)
	got, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, coreapi.Releases{Contracts: pw.ports.Schema}))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestAProofAgesWithItsOwnPluginAlone: go.errors.1 is bound in two tools and
// proven under both. Another bundle of lint-b's plugin ages lint-b's cell and
// leaves lint-a's. Another gragas build is no input: prove has nothing to run.
func TestAProofAgesWithItsOwnPluginAlone(t *testing.T) {
	t.Parallel()
	both := testedAs(model.Version{Name: "lint-a", Version: "2.5.0"}, model.Version{Name: "lint-b", Version: "2.5.0"})
	rules := proveBookValue(lintBToo, both, func(b *model.Book) { b.Identity.Tested.MinEngine = "0.3.0" })
	world := func(grid string, lintB model.Digest) proveWorld {
		more := map[string]string{}
		if grid != "" {
			more[proveGrid] = grid
		}
		pw := newProveWorldOf(t, rules, more)
		other := newProveWorldServingOf(t, "lint-b", rules, more).standin
		a, b := model.PluginRef{Name: "lint-a", Version: "1.0.0"}, model.PluginRef{Name: "lint-b", Version: "1.0.0"}
		pw.w.PluginsOf().Install(string(pw.root), b, other)
		pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{a: {Locked: proveBundle}, b: {Locked: lintB}})
		pw.w.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "2.5.0"})
		pw.w.SeedStep("lint-b", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
		return pw
	}
	first := world("", proveBundle)
	proved, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true))
	if err != nil || len(proved.Cells) != 2 {
		t.Fatalf("prove: %v, cells %+v", err, proved.Cells)
	}
	grid := read(t, first.w, first.root, proveGrid)

	patched := world(grid, proveBundle)
	ask := proveAsk(patched.root, true)
	ask.Engine += ".1"
	if _, err := coreapi.Prove(t.Context(), patched.ports, ask); err != nil || read(t, patched.w, patched.root, proveGrid) != grid {
		t.Errorf("prove under another build: %v; want the grid as it was", err)
	}

	aged := world(grid, "sha256:"+model.Digest(strings.Repeat("c2", 32)))
	out := proofCheck(t, aged.w, aged.root, true)
	if len(out.Proof) != 1 || !strings.Contains(out.Proof[0].Msg, "under lint-b 2.5.0 is older") {
		t.Errorf("proof findings %+v, want lint-b's alone", out.Proof)
	}
}

// TestAReleaseGivesNoPassRateOverAPartGrid: after its pair changed the one
// cell is left out, and the release has no pass rate; unchanged, it has one.
func TestAReleaseGivesNoPassRateOverAPartGrid(t *testing.T) {
	t.Parallel()
	grid := provedGridOf(t, proveBookValue(), nil)
	for good, value := range map[string]bool{"package x\n": true, "package y\n": false} {
		pw := newProveWorldOf(t, proveBookValue(), map[string]string{proveGrid: grid, "book/pairs/go.errors.1/1/good.go": good})
		got := releasePlanOf(t, pw)
		for _, n := range got.Bundle.Health {
			if n.Name == "proof-pass-rate" && (n.Value != nil) != value {
				t.Errorf("pair %q: proof-pass-rate = %+v, want a value %v", good, n, value)
			}
		}
	}
}

// explainProved is go.errors.1 as explain reads it in pw's rulebook.
func explainProved(t *testing.T, pw proveWorld) model.Explained {
	t.Helper()
	pw.w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json")...)
	assets := map[string]string{}
	for file, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", file)] = body
	}
	pw.w.SeedAssets(assets)
	got, err := coreapi.ExplainRule(t.Context(), pw.ports, pw.root, "go.errors.1", coreapi.ExplainAsk{Contracts: pw.ports.Schema})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestExplainShowsAnOldProofAsNotRun: explain reads the same comparison as
// check: a cell of another pair reads as not run, and one of a tool no plugin
// serves keeps its result and says its age was not compared.
// Risk: a rule shown as enforced by a pass of something else.
func TestExplainShowsAnOldProofAsNotRun(t *testing.T) {
	t.Parallel()
	grid := provedGridOf(t, proveBookValue(), nil)
	for name, tc := range map[string]struct {
		tool, good string
		result     model.Truth
		reason     string
	}{
		"the same":       {"lint-a", "package x\n", model.TruthPass, ""},
		"another pair":   {"lint-a", "package y\n", model.TruthNotRun, "older than what it was proven on"},
		"no plugin here": {"lint-b", "package x\n", model.TruthPass, "age not compared"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newProveWorldServingOf(t, tc.tool, proveBookValue(), map[string]string{proveGrid: grid, "book/pairs/go.errors.1/1/good.go": tc.good})
			got := explainProved(t, pw)
			cells := got.Rules[0].Bindings[0].Cells
			if len(cells) != 1 || cells[0].Result != tc.result || !strings.HasPrefix(string(cells[0].Reason), tc.reason) || (tc.reason == "") != (cells[0].Reason == "") {
				t.Errorf("cells = %+v, want %s with the reason %q", cells, tc.result, tc.reason)
			}
		})
	}
}
