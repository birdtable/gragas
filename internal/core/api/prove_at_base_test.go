package coreapi_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

const atBaseFinding = "errors.go:1:wrap-errors:wrap the error\n"

// changedWorld is the prove world of a rulebook on a base that changed
// go.errors.1's value from true to false, where bads answers the bad sides.
func changedWorld(t *testing.T, bads ...string) proveWorld {
	t.Helper()
	base := newProveWorldOf(t, proveBookValue(), nil)
	pw := newProveWorldOf(t, proveBookValue(boundAs(func(b *model.Binding) { b.Value = false })), nil)
	pw.ports.Tree = coreapi.ValuedAt(pw.ports.Tree, base.ports.Tree, "go.errors.1", "lint-a", "wrap-errors", true)
	pw.steps.bads = bads
	return pw
}

// TestProveRunsAChangedValueThatFailsAtTheBasesValue: the changed value is
// proven first; where an example does not hold there and holds at the base's,
// the cell passes, prove says at which value, and a second run keeps it.
// Planted failure: the failed case is not run again.
func TestProveRunsAChangedValueThatFailsAtTheBasesValue(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		bads  []string
		bound int
		word  model.Word
		said  bool
	}{
		{"holds at the changed value", []string{atBaseFinding}, 2, model.Done, false},
		{"holds at the base's value", []string{"", atBaseFinding}, 4, model.Done, true},
		{"holds at neither", []string{"", ""}, 4, model.Findings, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pw := changedWorld(t, c.bads...)
			got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
			if err != nil {
				t.Fatal(err)
			}
			if got.Word != c.word || pw.steps.bound != c.bound || len(got.Cells) != 1 {
				t.Fatalf("got %+v with %d runners bound, want %s and %d", got, pw.steps.bound, c.word, c.bound)
			}
			said := len(got.AtBase) == 1 && strings.HasPrefix(got.AtBase[0], "go.errors.1: ") && strings.HasSuffix(got.AtBase[0], ": true")
			if said != c.said || len(got.AtBase) > 1 {
				t.Errorf("said %q, want the base's value said: %v", got.AtBase, c.said)
			}
			if c.word != model.Done {
				return
			}
			ask := proveAsk(pw.root, true)
			ask.Run = "run-2"
			again, err := coreapi.Prove(t.Context(), pw.ports, ask)
			if err != nil {
				t.Fatal(err)
			}
			if again.Run != 0 || again.Wrote || pw.steps.bound != c.bound || !slices.Equal(again.AtBase, got.AtBase) {
				t.Errorf("a second run is %+v with %d runners bound, want the cell kept", again, pw.steps.bound)
			}
		})
	}
}

// TestARuleFallsBackToTheValueItsBaseProvedItAt: a line that changes a value
// falls back to what the base had, or to what the base's own row says it was
// proven at; a row no line touches says it for a third layer. Planted failure:
// the rows are not read.
func TestARuleFallsBackToTheValueItsBaseProvedItAt(t *testing.T) {
	t.Parallel()
	change := func(rule string, was, is any) project.BaseDifference {
		return project.BaseDifference{Rule: model.RuleID(rule), Kind: project.DiffValue, Tool: "lint-a", Key: "k", Was: was, Is: is}
	}
	kept := []model.Rule{{ID: "a.b.1"}, {ID: "a.b.2"}, {ID: "a.b.3"}}
	got := coreapi.Fallbacks(
		[]project.BaseDifference{change("a.b.1", 1, 2), change("a.b.2", 3, 4), change("a.b.9", 5, 6)},
		[]project.BaseDifference{change("a.b.2", 0, 3), change("a.b.3", 7, 8)}, []any{0, 7}, kept)
	want := []string{"a.b.1 lint-a k 1", "a.b.2 lint-a k 0", "a.b.3 lint-a k 7"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestProveHoldsOnlyABasesChangedRuleToTheBasesValue: an own rule that fails
// is not run again, and a rule whose examples cannot be run at the base's
// value keeps its failure. Planted failures: every failed case is run again;
// a cell that did not run is taken as one that passed.
func TestProveHoldsOnlyABasesChangedRuleToTheBasesValue(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		rule   string
		broken int
		bound  int
	}{
		{"an own rule", "go.other.1", 0, 2},
		{"a tool that cannot be run at the base's value", "go.errors.1", 3, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			base := newProveWorldOf(t, proveBookValue(), nil)
			pw := newProveWorldOf(t, proveBookValue(boundAs(func(b *model.Binding) { b.Value = false })), nil)
			pw.ports.Tree = coreapi.ValuedAt(pw.ports.Tree, base.ports.Tree, c.rule, "lint-a", "wrap-errors", true)
			pw.steps.bads = []string{""}
			pw.steps.onBind = func(n int) {
				if n == c.broken {
					pw.w.SeedStep("lint-a", plugin.Result{Kind: plugin.KindRun, Exit: new(2), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
				}
			}
			got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
			if err != nil {
				t.Fatal(err)
			}
			if got.Word != model.Findings || len(got.AtBase) != 0 || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthFail || pw.steps.bound != c.bound {
				t.Errorf("got %+v with %d runners bound, want the failure kept and %d", got, pw.steps.bound, c.bound)
			}
			notRun := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "did not run") })
			if notRun != (c.broken != 0) {
				t.Errorf("findings %+v, want one that says the tool did not run only where it did not", got.Findings)
			}
		})
	}
}

// TestWhatARunSaidOfARuleHeldAtTheBasesValueIsDropped: the changed run's word
// on a further bad example goes once every failed case of the rule passed at
// the base's value, and stays while one of them fails. Planted failure: what
// was said is kept, or dropped for any case that passed.
func TestWhatARunSaidOfARuleHeldAtTheBasesValueIsDropped(t *testing.T) {
	t.Parallel()
	said := []string{"lint-a 2.5.0: a.b.1 pair 1: x", "lint-a 2.5.0: a.b.2 pair 1: y", "lint-a 2.5.0: a.b.3 pair 1: z"}
	got := coreapi.Unhealed(said, "lint-a", "2.5.0", []model.RuleID{"a.b.1", "a.b.2", "a.b.2"}, []bool{true, true, false})
	if want := said[1:]; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestDifferencesSayTheValueARuleWasProvenAt: the rulebook's own row of a
// changed value says the value it was proven at; a row of a layer below, which
// this release did not prove, says nothing of it. Planted failure: no row
// says it, or every row of the setting does.
func TestDifferencesSayTheValueARuleWasProvenAt(t *testing.T) {
	t.Parallel()
	line := []project.BaseDifference{{Rule: "a.b.1", Kind: project.DiffValue, Tool: "lint-a", Key: "k", Was: 1, Is: 2}}
	got, err := coreapi.ProvenDifferences(line, "own", 7)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Differences []struct {
			Rulebook string `json:"rulebook"`
			ProvenAt int    `json:"proven_at"`
		} `json:"differences"`
	}
	if err := json.Unmarshal([]byte(got), &file); err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprintf("%+v", file.Differences); said != "[{Rulebook:below ProvenAt:0} {Rulebook:own ProvenAt:7}]" {
		t.Errorf("got %s, want proven_at in the row of own alone", said)
	}
}
