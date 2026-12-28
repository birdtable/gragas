package coreapi_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// secondBoundRule is go.errors.3, bound to lint-a on its own pair 1, placed at
// errors.go as go.errors.1's is.
const secondBoundRule = `  - id: go.errors.3
    statement: Name an error's cause.
    strength: must
    status: active
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
    pairs:
      - number: 1
        target: source
    bindings:
      - tool: lint-a
        target: source
        key: wrap-errors
        value: true
        severity: error
        pair: 1
        pair_path: errors.go
`

// twoBoundRules is the prove world's rules with go.errors.3 beside
// go.errors.1, and the files of its pair.
func twoBoundRules() (string, map[string]string) {
	rules := strings.Replace(proveRules(), "  - id: go.errors.2\n", secondBoundRule+"  - id: go.errors.2\n", 1)
	return rules, map[string]string{
		"book/pairs/go.errors.3/1/good.go": "package x\n",
		"book/pairs/go.errors.3/1/bad.go":  "package x // bad\n",
	}
}

// cellOf is the result of the grid's cell of rule's binding.
func cellOf(cells []model.Cell, rule string) (model.Truth, bool) {
	for _, c := range cells {
		if strings.HasPrefix(c.Binding, rule+"#") {
			return c.Result, true
		}
	}
	return "", false
}

// TestProveHeldToOneRuleRunsOnlyItsFolders: go.errors.1 and go.errors.3 both
// place errors.go, so a full run gives each its own folder. A run held to
// go.errors.3 runs that folder alone, one case, and says the other is still to
// be proved; a full run after it runs what is left, and then the rule's run
// has nothing to run. Risk: a rule's run that takes as long as the whole
// tool's, or a cell keyed beside the chosen rule alone, which every later read
// takes for out of date.
func TestProveHeldToOneRuleRunsOnlyItsFolders(t *testing.T) {
	t.Parallel()
	rules, pairs := twoBoundRules()
	pw := newProveWorld(t, rules, pairs)
	ask := proveAsk(pw.root, true)
	ask.Only = []string{"go.errors.3"}
	var told [][2]int
	ask.Judged = func(done, of int) { told = append(told, [2]int{done, of}) }
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Run != 1 || got.Kept != 0 || got.Alongside != 0 || got.Unproved != 1 || len(got.Planned) != 1 || len(got.Cells) != 1 {
		t.Fatalf("got %+v, want the named rule's one case run and the other left to prove", got)
	}
	if r, ok := cellOf(got.Cells, "go.errors.3"); !ok || r == model.TruthNotRun {
		t.Errorf("go.errors.3's cell is %q, want it run", r)
	}
	if len(told) != 2 || told[0] != [2]int{0, 1} || told[1] != [2]int{1, 1} {
		t.Errorf("judged %v, want 0 of 1 and then 1 of 1", told)
	}
	again := proveAsk(pw.root, true)
	again.Run, again.Only = "run-2", []string{"go.errors.3"}
	kept, err := coreapi.Prove(t.Context(), pw.ports, again)
	if err != nil {
		t.Fatal(err)
	}
	if kept.Run != 0 || kept.Kept != 1 || kept.Wrote || kept.Unproved != 1 {
		t.Fatalf("a second run held to the rule is %+v, want nothing run or written", kept)
	}
	all := proveAsk(pw.root, true)
	all.Run = "run-3"
	full, err := coreapi.Prove(t.Context(), pw.ports, all)
	if err != nil {
		t.Fatal(err)
	}
	// the placed cases of a job are planned together, so both run
	if full.Run != 2 || full.Unproved != 0 || len(full.Cells) != 2 {
		t.Fatalf("a full run after it is %+v, want both cases run", full)
	}
	after := proveAsk(pw.root, false)
	after.Only = []string{"go.errors.3"}
	last, err := coreapi.Prove(t.Context(), pw.ports, after)
	if err != nil {
		t.Fatal(err)
	}
	if !last.Current || last.Run != 0 || last.Kept != 2 || last.Unproved != 0 {
		t.Fatalf("a dry run held to the rule after it is %+v, want both cells kept", last)
	}
}

// TestProveHeldToAPartIsHeldToItsRules: the part's slug holds every rule of
// the part, so both cases are planned.
func TestProveHeldToAPartIsHeldToItsRules(t *testing.T) {
	t.Parallel()
	rules, pairs := twoBoundRules()
	pw := newProveWorld(t, rules, pairs)
	ask := proveAsk(pw.root, false)
	ask.Only = []string{"go"}
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || got.Run != 2 {
		t.Fatalf("got %+v, want both cases planned", got)
	}
}

// TestProveHeldToARuleWithNoBindingHasNothingToProve: go.errors.2 binds no
// tool, so a run held to it proves nothing, though the book binds another.
func TestProveHeldToARuleWithNoBindingHasNothingToProve(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	ask := proveAsk(pw.root, true)
	ask.Only = []string{"go.errors.2"}
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || !got.Nothing || pw.steps.bound != 0 || read(t, pw.w, pw.root, proveGrid) != "" {
		t.Fatalf("got %+v, want done with nothing to prove", got)
	}
}

// TestProveHeldToAWordTheBookDoesNotHaveIsErrNotInBook: the word is named.
func TestProveHeldToAWordTheBookDoesNotHaveIsErrNotInBook(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	ask := proveAsk(pw.root, true)
	ask.Only = []string{"go.errors.1", "sql"}
	_, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if !errors.Is(err, coreapi.ErrNotInBook) || !strings.Contains(err.Error(), `"sql"`) {
		t.Fatalf("err = %v, want ErrNotInBook naming sql", err)
	}
}

// TestProveDryRunSaysWhetherAnApplyWouldChangeNothing: before any grid, the
// plan has a case to run, so it is not current; after the apply, a dry run
// has none and the grid it would write is the one there: current.
func TestProveDryRunSaysWhetherAnApplyWouldChangeNothing(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	before, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil {
		t.Fatal(err)
	}
	if before.Current {
		t.Fatalf("a dry run with a case to run is %+v, want not current", before)
	}
	if _, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true)); err != nil {
		t.Fatal(err)
	}
	after, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, false))
	if err != nil {
		t.Fatal(err)
	}
	if !after.Current || after.Run != 0 || len(after.Cells) != 1 {
		t.Fatalf("a dry run after the apply is %+v, want current with the grid's one cell", after)
	}
}

// TestProveShowReadsTheLastGrid: no grid is not ready; after an apply the
// grid's cell is shown with its word, and the show writes nothing. Each row
// names its binding by its rule and entry, and a binding the book no longer
// has by its rule and a short digest. Risk: a table whose result a long
// binding digest pushes off an 80-column screen.
func TestProveShowReadsTheLastGrid(t *testing.T) {
	t.Parallel()
	pw := newProveWorld(t, proveRules(), nil)
	none, err := coreapi.ProveShow(t.Context(), pw.ports, pw.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if none.Word != model.NotReady || none.Exists || none.Unaged || none.File != proveGrid {
		t.Fatalf("a show before any run is %+v, want not ready, no grid at %s", none, proveGrid)
	}
	pw.steps.bad = ""
	if _, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true)); err != nil {
		t.Fatal(err)
	}
	journal := proveRuns(t, pw)
	got, err := coreapi.ProveShow(t.Context(), pw.ports, pw.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Findings || !got.Exists || !got.Unaged || len(got.Cells) != 1 || got.Tested == nil {
		t.Fatalf("a show after a failing run is %+v, want findings with the one cell and the tested set", got)
	}
	if !reflect.DeepEqual(proveRuns(t, pw), journal) {
		t.Error("the show journalled")
	}
	rows := coreapi.ProofRows(got.Cells, got.Names, coreapi.SayBeforeCut(nil, ""))
	if r := rows[0]; r.Rule != "go.errors.1" || !strings.HasPrefix(r.Entry, r.Tool+" source: ") || r.Binding != got.Cells[0].Binding {
		t.Errorf("the cell's row is %+v, want go.errors.1 named by its entry, the binding kept", r)
	}
	gone := "go.errors.9#" + strings.Repeat("ab", 32)
	if r := coreapi.ProofRows([]model.Cell{{Binding: gone}}, got.Names, coreapi.SayBeforeCut(nil, ""))[0]; r.Rule != "go.errors.9" || r.Entry != "#abababababab" {
		t.Errorf("a binding the book no longer has is named %q %q, want go.errors.9 #abababababab", r.Rule, r.Entry)
	}
}

// TestProveJudgesItsGridByTheOneClassifier: the apply's passing cell under
// lint-a 2.5.0 ends done with no finding. The book's tested set then gains
// lint-a 2.6.0: every cell of the grid still passes, and the show ends
// findings, the one proof.Classify gives, a version of the tested set with no
// cell, placed at the rule's file and line as check places it. Risk: prove
// calling done a grid that check in the same rulebook finds wrong.
func TestProveJudgesItsGridByTheOneClassifier(t *testing.T) {
	t.Parallel()
	first := newProveWorld(t, proveRules(), nil)
	done, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if done.Word != model.Done || len(done.Findings) != 0 {
		t.Fatalf("the apply is %+v, want done with no finding", done)
	}
	two := bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n    - {name: lint-a, version: 2.6.0}\n  min_engine: 0.1.0\n"
	pw := newProveWorld(t, proveRules(), map[string]string{"book/rulebook.yaml": two, proveGrid: read(t, first.w, first.root, proveGrid)})
	got, err := coreapi.ProveShow(t.Context(), pw.ports, pw.root, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Fatalf("the grid shown holds %+v, want its one passing cell", got.Cells)
	}
	rep, err := coreapi.LoadBook(t.Context(), pw.ports, pw.root)
	if err != nil {
		t.Fatal(err)
	}
	want := proof.Classify(nil, rep.Book, got.Cells)
	if got.Word != model.Findings || len(got.Findings) != 1 || len(want) != 1 {
		t.Fatalf("the show is %s with %+v, the classifier %+v; want findings, the one finding of both", got.Word, got.Findings, want)
	}
	f := got.Findings[0]
	if f.Kind != model.GateProofNotRun || f.Msg != want[0].Msg || !strings.Contains(f.Msg, "lint-a 2.6.0") {
		t.Errorf("the finding is %+v, want the classifier's not run of lint-a 2.6.0, %q", f, want[0].Msg)
	}
	if f.File != "book/language/go/rules/errors.yaml" || f.Line < 1 {
		t.Errorf("the finding is at %s:%d, want the rule's line in book/language/go/rules/errors.yaml", f.File, f.Line)
	}
}

// TestProveShowOfAFolderWithNoRulebookIsErrNoBook.
func TestProveShowOfAFolderWithNoRulebookIsErrNoBook(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/empty", map[string]string{"a.txt": "a"})
	if _, err := coreapi.ProveShow(t.Context(), w.Ports(), root, nil); !errors.Is(err, coreapi.ErrNoBook) {
		t.Fatalf("err = %v, want ErrNoBook", err)
	}
}

// TestProveWritesNoGridItCouldNotReadBack: the grid one world's apply wrote,
// planted in a second world as failing its contract, is refused there before
// it is written; the apply fails and writes nothing. Risk: a grid that ends
// done and that explain and every later run refuse to read, as a minimum
// engine that is not a semver made.
func TestProveWritesNoGridItCouldNotReadBack(t *testing.T) {
	t.Parallel()
	first := newProveWorld(t, proveRules(), nil)
	if _, err := coreapi.Prove(t.Context(), first.ports, proveAsk(first.root, true)); err != nil {
		t.Fatal(err)
	}
	grid := read(t, first.w, first.root, proveGrid)
	pw := newProveWorld(t, proveRules(), nil)
	pw.w.Plant("v3/document-grid.schema.json", []byte(grid), model.Problem{Msg: "minimum_engine is not a semver"})
	_, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err == nil || !strings.Contains(err.Error(), "not one it could read back") {
		t.Fatalf("err = %v, want the grid refused before it is written", err)
	}
	if read(t, pw.w, pw.root, proveGrid) != "" {
		t.Error("a grid the reader refuses was written")
	}
}
