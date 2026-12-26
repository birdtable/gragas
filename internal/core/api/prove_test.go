package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// proveGrid is where the prove world's grid is: its rulebook is in book/.
const proveGrid = "book/proof/grid.json"

// proveBundle is the digest of the stand-in's bundle the prove world's lock
// names.
const proveBundle = model.Digest("sha256:" + "b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1b1")

// proveRules is the preset rules with go.errors.1 active and its binding
// naming pair 1, its examples placed at errors.go.
func proveRules() string {
	return strings.Replace(presetRulesActive(), "        severity: error\n", "        severity: error\n        pair: 1\n        pair_path: errors.go\n", 1)
}

// proveWorld is a repository at /repo whose rulebook, in book/, tests lint-a
// at 2.5.0, with pair 1 of go.errors.1 and rules; lint-a 2.5.0 is on the
// machine and served by the stand-in, whose run is the one step lint-a with
// the placed examples. Its Steps answer the bad side of a batch with bad and
// the good side with nothing, and count the runners bound.
type proveWorld struct {
	w     *porttest.World
	root  model.Root
	ports port.Ports
	steps *sidedSteps
	// standin is the plugin that serves the tool.
	standin *porttest.StandinPlugin
}

func newProveWorld(t *testing.T, rules string, more map[string]string) proveWorld {
	t.Helper()
	return newProveWorldServing(t, "lint-a", rules, more)
}

// newProveWorldServing is the prove world with tool, in place of lint-a, the
// one the stand-in serves and the machine has at 2.5.0.
func newProveWorldServing(t *testing.T, tool, rules string, more map[string]string) proveWorld {
	t.Helper()
	return newProveWorldAt(t, tool, "1.0.0", rules, more)
}

// newProveWorldAt is the prove world whose stand-in serves tool at version,
// as both the manifest's version and the installed ref's.
func newProveWorldAt(t *testing.T, tool, version, rules string, more map[string]string) proveWorld {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/document-grid.schema.json")...)
	seedGridAssets(t, w)
	w.Instant(time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))
	files := map[string]string{
		"book/rulebook.yaml":                 bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n  min_engine: 0.1.0\n",
		"book/structure.yaml":                ruleStructure,
		"book/sources.yaml":                  promoteSources,
		"book/language/go/rules/errors.yaml": rules,
		"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
		"book/pairs/go.errors.1/1/good.go":   "package x\n",
		"book/pairs/go.errors.1/1/bad.go":    "package x // bad\n",
	}
	maps.Copy(files, more)
	root := w.Seed("/repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = tool
	p.Facts.Version = version
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Extends = true
	p.Facts.CodeConfigs = []string{} // the tool runs no config file as code
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	p.Facts.Build.Mark = true
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=2.0.0 <3.0.0", VersionArgv: []string{"--version"}}}}
	plan := p.OnPlan
	p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if in.For != plugin.ForRun {
			return plan(in)
		}
		return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: tool, Argv: in.Fixtures}}}}, nil
	}
	ref := model.PluginRef{Name: tool, Version: version}
	w.PluginsOf().Install(string(root), ref, p)
	w.SeedBundles(string(root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle}})
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "2.5.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	ports := w.Ports()
	s := &sidedSteps{Steps: ports.Steps, bad: "errors.go:1:wrap-errors:wrap the error\n"}
	ports.Steps = s
	return proveWorld{w: w, root: root, ports: ports, steps: s, standin: p}
}

// seedGridAssets seeds the contract's schemas, which the grid is read with.
func seedGridAssets(t *testing.T, w *porttest.World) {
	t.Helper()
	entries, err := os.ReadDir(gridSchemas)
	if err != nil {
		t.Fatal(err)
	}
	assets := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(path.Join(gridSchemas, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		assets[contract.SchemaDir+"/v3/"+e.Name()] = string(b)
	}
	w.SeedAssets(assets)
}

// sidedSteps is the world's Steps with the run's output by side: proof.Run
// prepares the good side of a batch first and the bad side second, so an odd
// runner bound is a good side, answered with nothing, and an even one a bad
// side, answered with bad. scopes is what each runner was bound with.
type sidedSteps struct {
	port.Steps
	bad    string
	bound  int
	scopes []plugin.Scope
}

func (s *sidedSteps) Bind(ctx context.Context, sc plugin.Scope) (port.StepRunner, error) {
	r, err := s.Steps.Bind(ctx, sc)
	if err != nil {
		return nil, err
	}
	s.bound++
	s.scopes = append(s.scopes, sc)
	out := ""
	if s.bound%2 == 0 {
		out = s.bad
	}
	return sidedRunner{StepRunner: r, out: out}, nil
}

type sidedRunner struct {
	port.StepRunner
	out string
}

func (r sidedRunner) Run(ctx context.Context, round, step int, st plugin.Step) (plugin.Result, error) {
	res, err := r.StepRunner.Run(ctx, round, step, st)
	if err == nil && res.Kind == plugin.KindRun {
		res.Stdout = &plugin.Bytes{Text: new(r.out)}
	}
	return res, err
}

func proveAsk(root model.Root, apply bool) coreapi.ProveAsk {
	return coreapi.ProveAsk{Root: root, Command: "gragas prove", Engine: "v0.1.0 (abc1234) go1", MinimumEngine: model.DocumentsEngine, Run: "run-1", Level: model.Isolated, Apply: apply}
}

// TestProveWithoutApplyPlansAndWritesNothing: a dry run plans the one case of
// the book's one binding, runs no tool, writes no grid and journals nothing.
func TestProveWithoutApplyPlansAndWritesNothing(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || got.File != proveGrid || got.Run != 1 || got.Kept != 0 || got.Wrote {
		t.Fatalf("got %+v, want done, a plan of one case for %s, nothing written", got, proveGrid)
	}
	if pw.steps.bound != 0 {
		t.Errorf("a dry run bound %d step runners, want none", pw.steps.bound)
	}
	if read(t, pw.w, pw.root, proveGrid) != "" || len(proveRuns(t, pw)) != 0 {
		t.Errorf("a dry run wrote the grid or the journal")
	}
}

// TestProveApplyWritesTheGridAndASecondRunChangesNothing: the apply runs both
// sides, the cell passes, the grid is written with the tested set it
// proposes, and the journal holds the run's intent, the copy of the grid as
// it was (none), the step that replaces it, and a close naming the file's
// digests before and after, as the write path journals a file. A second
// apply on the same tree runs nothing, writes nothing and journals nothing; a
// forced one runs the case again and, the cell the same, writes nothing.
func TestProveApplyWritesTheGridAndASecondRunChangesNothing(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || !got.Wrote || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Fatalf("got %+v, want done with one passing cell written", got)
	}
	if pw.steps.bound != 2 {
		t.Errorf("bound %d step runners, want 2, one a side", pw.steps.bound)
	}
	grid := read(t, pw.w, pw.root, proveGrid)
	if grid == "" || !strings.Contains(grid, `"lint-a"`) {
		t.Fatalf("the grid is %q, want the cell of lint-a", grid)
	}
	journal := proveRuns(t, pw)
	after := digest.Hex([]byte(grid))
	if len(journal) != 1 || journal[0].Outcome != "done" || len(journal[0].Kept) != 1 {
		t.Fatalf("the journal holds %+v, want the write's one run, done, with one kept file", journal)
	}
	if k := journal[0].Kept[0]; k.Path != proveGrid || k.Existed || k.Before != "" || k.After != after {
		t.Errorf("the kept file is %+v, want %s that did not exist, with the digest %s after", k, proveGrid, after)
	}
	if e := apply.ExtraOf(journal[0]); !strings.Contains(string(e.Detail), `"write":"`+proveGrid+`"`) {
		t.Errorf("the run's extra is %+v, want it naming the grid it writes", e)
	}

	ask := proveAsk(pw.root, true)
	ask.Run = "run-2"
	again, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if again.Word != model.Done || again.Run != 0 || again.Kept != 1 || again.Wrote || pw.steps.bound != 2 {
		t.Fatalf("a second run is %+v with %d runners bound, want done, nothing run or written", again, pw.steps.bound)
	}
	if read(t, pw.w, pw.root, proveGrid) != grid || !reflect.DeepEqual(proveRuns(t, pw), journal) {
		t.Errorf("a second run changed the grid or the journal")
	}

	ask.Run, ask.Force = "run-3", true
	forced, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if forced.Run != 1 || forced.Wrote || pw.steps.bound != 4 || read(t, pw.w, pw.root, proveGrid) != grid {
		t.Errorf("a forced run is %+v with %d runners bound, want the case run again and the same grid not written", forced, pw.steps.bound)
	}
}

// TestProveOfACellThatFailsEndsWithFindings: the bad example draws no finding,
// so the cell fails; the grid is written with it and the word is findings.
func TestProveOfACellThatFailsEndsWithFindings(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.steps.bad = ""
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Findings || !got.Wrote || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthFail {
		t.Fatalf("got %+v, want findings with one failing cell written", got)
	}
}

// TestProveOfARootAnotherRunHoldsIsBusy: the root lock is held, so prove ends
// busy, runs nothing and writes nothing.
func TestProveOfARootAnotherRunHoldsIsBusy(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.w.HoldLock(pw.root, model.RootLock, time.Date(2026, 11, 29, 9, 59, 0, 0, time.UTC).Unix())
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Busy || pw.steps.bound != 0 || read(t, pw.w, pw.root, proveGrid) != "" {
		t.Fatalf("got %+v with %d runners bound, want busy, nothing run or written", got, pw.steps.bound)
	}
}

// TestProveWithNoToolOfTheTestedSetIsNotReady: the tested set names lint-a at
// a version no plugin serves, so no job can be built: not ready, lint-a named.
func TestProveWithNoToolOfTheTestedSetIsNotReady(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), map[string]string{
		"book/rulebook.yaml": bookIdentity + "tested:\n  tools:\n    - {name: lint-b, version: 1.0.0}\n  min_engine: 0.1.0\n",
	})
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.NotReady || len(got.Unserved) != 1 || got.Unserved[0] != "lint-a" || read(t, pw.w, pw.root, proveGrid) != "" {
		t.Fatalf("got %+v, want not ready naming lint-a, nothing written", got)
	}
}

// TestProveOfABookWithNoBindingHasNothingToProve: done, nothing run or written.
func TestProveOfABookWithNoBindingHasNothingToProve(t *testing.T) {
	t.Parallel()
	rules := "format: 3\npart: go\nconcern: errors\nrules: []\n"
	pw := newProveWorld(t, rules, nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || !got.Nothing || pw.steps.bound != 0 || read(t, pw.w, pw.root, proveGrid) != "" {
		t.Fatalf("got %+v, want done with nothing to prove", got)
	}
}

// TestProveOfAFolderWithNoRulebookIsErrNoBook.
func TestProveOfAFolderWithNoRulebookIsErrNoBook(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/empty", map[string]string{"a.txt": "a"})
	if _, err := coreapi.Prove(t.Context(), w.Ports(), proveAsk(root, true)); !errors.Is(err, coreapi.ErrNoBook) {
		t.Fatalf("err = %v, want ErrNoBook", err)
	}
}

// shortJournal is a FileJournal whose changes write one byte less than asked:
// a write the goal's re-read must catch.
type shortJournal struct{ port.FileJournal }

func (s shortJournal) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := s.FileJournal.Begin(root, run, extra)
	return shortChange{ch}, err
}

type shortChange struct{ port.FileChange }

func (s shortChange) Replace(p string, data []byte, holds string) error {
	return s.FileChange.Replace(p, data[:len(data)-1], holds)
}

// TestProveRefusesAGridThatDoesNotReadBackAsWritten: the goal reads the file
// again, and bytes other than the grid's are the run's error; the run is
// rolled back (ruling 2), so no grid is left that does not hold what the run
// meant.
func TestProveRefusesAGridThatDoesNotReadBackAsWritten(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.ports.FileJournal = shortJournal{pw.ports.FileJournal}
	_, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err == nil || !strings.Contains(err.Error(), "does not hold the grid just written") {
		t.Fatalf("err = %v, want the re-read to refuse the grid", err)
	}
	runs := proveRuns(t, pw)
	if len(runs) != 1 || runs[0].Outcome != "rolled back" {
		t.Errorf("the journal holds %+v, want the one run rolled back", runs)
	}
	if _, there := pw.w.File(pw.root, proveGrid); there {
		t.Error("the grid is still there after the roll-back, want it removed")
	}
}

// failingJournal is a FileJournal whose changes make the replace and then say
// it failed: a grid written that the run cannot know was, as a crash after
// the rename leaves it.
type failingJournal struct{ port.FileJournal }

func (f failingJournal) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := f.FileJournal.Begin(root, run, extra)
	return failingChange{ch}, err
}

type failingChange struct{ port.FileChange }

func (f failingChange) Replace(p string, data []byte, holds string) error {
	if err := f.FileChange.Replace(p, data, holds); err != nil {
		return err
	}
	return errors.New("the disk went away")
}

// TestAProveWhoseWriteFailsIsRolledBackAndTheGridTakenAway (ruling 2): a
// replace that fails after the file is written ends the run rolled back, never
// done over a file it may have changed, and the grid, which did not exist, is
// removed by the roll-back itself. Risk: a half-written proof run left in the
// tree.
func TestAProveWhoseWriteFailsIsRolledBackAndTheGridTakenAway(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.ports.FileJournal = failingJournal{pw.ports.FileJournal}
	_, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err == nil || !strings.Contains(err.Error(), "the disk went away") {
		t.Fatalf("err = %v, want the replace's error", err)
	}
	runs := proveRuns(t, pw)
	if len(runs) != 1 || runs[0].Outcome != "rolled back" || len(runs[0].Kept) != 1 || runs[0].Kept[0].Path != proveGrid {
		t.Fatalf("the journal holds %+v, want the one run rolled back over the grid", runs)
	}
	if _, there := pw.w.File(pw.root, proveGrid); there {
		t.Error("the grid is still there after the roll-back, want it removed")
	}
}

// proveRuns is the runs of the prove world's file journal, newest first.
func proveRuns(t *testing.T, pw proveWorld) []model.FileRun {
	t.Helper()
	runs, err := pw.ports.FileJournal.Runs(pw.root)
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

// lintBBinding is a second binding of go.errors.1, of lint-b, on the same pair.
const lintBBinding = `      - tool: lint-b
        target: source
        key: wrap-errors
        value: true
        severity: error
        pair: 1
        pair_path: errors.go
`

// TestProveKeepsTheCellsOfAToolThisMachineDoesNotServe: a grid written where
// lint-a is served is proved again where only lint-b is. The cell of lint-a,
// whose binding the book still has, is kept as it was beside the new cell of
// lint-b; once the book drops lint-a's binding, its cell goes.
func TestProveKeepsTheCellsOfAToolThisMachineDoesNotServe(t *testing.T) {
	t.Parallel()
	first := newProveWorld(t, proveRules(), nil)
	if _, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true)); err != nil {
		t.Fatal(err)
	}
	grid := read(t, first.w, first.root, proveGrid)
	both := bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n    - {name: lint-b, version: 2.5.0}\n  min_engine: 0.1.0\n"
	rules := strings.Replace(proveRules(), "        pair_path: errors.go\n", "        pair_path: errors.go\n"+lintBBinding, 1)
	pw := newProveWorldServing(t, "lint-b", rules, map[string]string{"book/rulebook.yaml": both, proveGrid: grid})
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || !got.Wrote || got.Run != 1 || got.Kept != 1 || len(got.Unserved) != 1 || got.Unserved[0] != "lint-a" {
		t.Fatalf("got %+v, want lint-b's case run, lint-a's cell kept and lint-a unserved", got)
	}
	tools := map[string]bool{}
	for _, c := range got.Cells {
		tools[c.Tool] = true
	}
	if len(got.Cells) != 2 || !tools["lint-a"] || !tools["lint-b"] {
		t.Fatalf("the grid's cells are %+v, want one of lint-a and one of lint-b", got.Cells)
	}
	written := read(t, pw.w, pw.root, proveGrid)
	if !strings.Contains(written, `"lint-a"`) || !strings.Contains(written, `"lint-b"`) {
		t.Errorf("the grid written is %s, want the cells of both tools", written)
	}
}

// TestProveDropsTheCellOfABindingTheBookDropped: the grid holds lint-a's cell
// from another machine, and the tested set still names lint-a 2.5.0, but the
// book's one binding is now lint-b's. The cell's binding is gone, so the cell
// is too, though no job here is for lint-a and its version is tested.
func TestProveDropsTheCellOfABindingTheBookDropped(t *testing.T) {
	t.Parallel()
	first := newProveWorld(t, proveRules(), nil)
	if _, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true)); err != nil {
		t.Fatal(err)
	}
	grid := read(t, first.w, first.root, proveGrid)
	both := bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n    - {name: lint-b, version: 2.5.0}\n  min_engine: 0.1.0\n"
	dropped := strings.Replace(proveRules(), "tool: lint-a", "tool: lint-b", 1)
	pw := newProveWorldServing(t, "lint-b", dropped, map[string]string{"book/rulebook.yaml": both, proveGrid: grid})
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Kept != 0 || len(got.Cells) != 1 || got.Cells[0].Tool != "lint-b" {
		t.Fatalf("with lint-a's binding gone the run is %+v, want lint-b's cell alone", got)
	}
	if written := read(t, pw.w, pw.root, proveGrid); strings.Contains(written, `"lint-a"`) {
		t.Errorf("the grid written is %s, want no cell of lint-a", written)
	}
}

// TestProveDropsTheCellOfAVersionTheTestedSetDropped: the grid holds lint-a
// 2.4.0's cell, failing, written while the tested set named 2.4.0. The set now
// names 2.5.0 alone, which this machine runs and passes. The 2.4.0 cell goes:
// kept, it would fail the binding on every later run, as Truths reads every
// version's cell.
func TestProveDropsTheCellOfAVersionTheTestedSetDropped(t *testing.T) {
	t.Parallel()
	old := bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.4.0}\n  min_engine: 0.1.0\n"
	first := newProveWorld(t, proveRules(), map[string]string{"book/rulebook.yaml": old})
	first.w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "2.4.0"})
	first.steps.bad = ""
	was, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(was.Cells) != 1 || was.Cells[0].ToolVersion != "2.4.0" || was.Cells[0].Result != model.TruthFail {
		t.Fatalf("the first grid's cells are %+v, want lint-a 2.4.0 failing", was.Cells)
	}
	pw := newProveWorld(t, proveRules(), map[string]string{proveGrid: read(t, first.w, first.root, proveGrid)})
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || got.Kept != 0 || len(got.Cells) != 1 || got.Cells[0].ToolVersion != "2.5.0" || got.Cells[0].Result != model.TruthPass {
		t.Fatalf("got %+v, want done with lint-a 2.5.0's passing cell alone", got)
	}
	if written := read(t, pw.w, pw.root, proveGrid); strings.Contains(written, `"2.4.0"`) {
		t.Errorf("the grid written is %s, want no cell of 2.4.0", written)
	}
}

// TestProveOfABookWithNoTestedSetRunsTheVersionFoundAndProposesIt: the book
// names no tested set, so lint-a is run at the version found on the machine,
// 2.5.0, and the grid proposes it. Finding it binds one runner, whose version
// ask is journalled under a read run closed at once, so the dry run leaves no
// open run; the apply binds one more to find it and one for each side.
func TestProveOfABookWithNoTestedSetRunsTheVersionFoundAndProposesIt(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), map[string]string{"book/rulebook.yaml": bookIdentity})
	dry, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil {
		t.Fatal(err)
	}
	if dry.Word != model.Done || dry.Run != 1 || dry.Wrote || len(dry.Unserved) != 0 || pw.steps.bound != 1 {
		t.Fatalf("a dry run is %+v with %d runners bound, want one case planned at the version found", dry, pw.steps.bound)
	}
	if runs := proveRuns(t, pw); len(runs) == 0 || runs[0].Outcome == "" {
		t.Fatalf("the dry run's journal is %+v, want the find's read run ended", runs)
	}
	// The dry run's find was bound first, so the apply's find is even and its
	// good side odd, as sidedSteps reads the sides. The clock moves on, so the
	// apply's read run has an id of its own.
	pw.w.Instant(time.Unix(now+60, 0))
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || !got.Wrote || len(got.Cells) != 1 || got.Cells[0].ToolVersion != "2.5.0" || pw.steps.bound != 4 {
		t.Fatalf("got %+v with %d runners bound, want one passing cell of lint-a 2.5.0", got, pw.steps.bound)
	}
	set := got.Proposal.Set
	if len(set.Tools) != 1 || set.Tools[0].Name != "lint-a" || set.Tools[0].Version != "2.5.0" {
		t.Errorf("the proposed tested set is %+v, want lint-a 2.5.0", set)
	}
}

// TestProveOfASetThatNamesNoToolRunsTheVersionFound: a tested set of
// min_engine alone names no version to run, so each tool is run at the version
// found, as with no tested set.
// Risk: prove runs nothing and ends done.
func TestProveOfASetThatNamesNoToolRunsTheVersionFound(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), map[string]string{"book/rulebook.yaml": bookIdentity + "tested:\n  min_engine: 0.1.0\n"})
	// The dry run first and the clock moved on, as sidedSteps reads the sides.
	if _, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false)); err != nil {
		t.Fatal(err)
	}
	pw.w.Instant(time.Unix(now+60, 0))
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || len(got.Cells) != 1 || got.Cells[0].ToolVersion != "2.5.0" {
		t.Errorf("got %s with the findings %+v, want one cell of lint-a 2.5.0, the version found", got.Word, got.Findings)
	}
}

// A tool that is not ready is named with why, in the words of the find: it
// says where it looked and what to do.
// Risk: "not ready" with a tool installed and nothing that says why it was
// not taken.
func TestProveOfAToolNotFoundSaysWhy(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), map[string]string{"book/rulebook.yaml": bookIdentity})
	pw.standin.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=9.0.0", VersionArgv: []string{"--version"}}}}
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.NotReady || !slices.Equal(got.Unserved, []string{"lint-a"}) {
		t.Fatalf("got %+v, want not ready for lint-a", got)
	}
	if why := got.Missing["lint-a"]; !strings.Contains(why, "lint-a") || !strings.Contains(why, ">=9.0.0") {
		t.Errorf("why is %q, want the find's own words, with the range", why)
	}
}

// TestProveOfAToolThatCannotRunSaysSoAndIsNotDone: the tool exits with a
// failure and reads no finding, so its cell is not run, the grid is written,
// and the run ends on a finding that says what was said.
func TestProveOfAToolThatCannotRunSaysSoAndIsNotDone(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.steps.bad = ""
	pw.w.SeedStep("lint-a", plugin.Result{Kind: plugin.KindRun, Exit: new(2), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Findings || !got.Wrote || len(got.Cells) != 1 || got.Cells[0].Reason != model.ReasonToolFailed {
		t.Fatalf("got %+v, want findings, with one cell written, not run, tool failed", got)
	}
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
		return f.Entity == "lint-a" && strings.Contains(f.Msg, "did not run") && strings.Contains(f.Msg, "exited 2")
	}) {
		t.Errorf("findings %+v, want one of lint-a that says it did not run and why", got.Findings)
	}
}

// TestProveSaysOnceThatAPluginDoesNotSayWhatItsToolRead: the pairs of such a
// plugin stay counted, and the unknown is shown, one line for the plugin.
func TestProveSaysOnceThatAPluginDoesNotSayWhatItsToolRead(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	ask := proveAsk(pw.root, true)
	var said []string
	ask.Hint = func(line string) { said = append(said, line) }
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Fatalf("got %+v, want done with the cell still passing", got)
	}
	if len(said) != 1 || !strings.HasSuffix(said[0], " does not say which files its tool read") {
		t.Errorf("said %q, want the one line", said)
	}
	if len(got.Unsaid) != 1 || len(said) == 1 && !strings.HasPrefix(said[0], got.Unsaid[0]+" ") {
		t.Errorf("Unsaid = %q, want the plugin the line names, for --json", got.Unsaid)
	}
}

// TestProveHandsTheReadOnToTheProof: a plugin with files-read whose tool read
// nothing gives a cell not run, tool failed, with the file named, never a
// pass or a fail.
func TestProveHandsTheReadOnToTheProof(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	pw.standin.Facts.Needs = []string{plugin.FeatureFilesRead}
	findings := pw.standin.OnFindings
	pw.standin.OnFindings = func(in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
		out, err := findings(in)
		out.Read = []string{}
		return out, err
	}
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cells) != 1 || got.Cells[0].Result != model.TruthNotRun || got.Cells[0].Reason != model.ReasonToolFailed {
		t.Fatalf("got %+v, want the cell not run, tool failed", got.Cells)
	}
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
		return strings.Contains(f.Msg, "did not read") && strings.Contains(f.Msg, ".go")
	}) {
		t.Errorf("findings = %+v, want one naming the file not read", got.Findings)
	}
}
