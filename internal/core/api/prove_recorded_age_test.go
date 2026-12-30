package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestACellOfGragasIsReadAtItsAge proves a rule by its pair of recorded runs and explains it from the grid that wrote.
// Risk: a rule reads as proven by a pair that is another one now, or by a way of judging that is no longer this one's.
func TestACellOfGragasIsReadAtItsAge(t *testing.T) {
	t.Parallel()
	good, bad := storeExample(false, nil), storeExample(true, nil)
	w, root, ports := recordedProof{judge: "compare-write", good: good, bad: bad}.seeded(t)
	if got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true)); err != nil || !got.Wrote {
		t.Fatalf("the proof is not written: %+v, %v", got, err)
	}
	grid, ok := w.File(root, proveGrid)
	if !ok || !strings.Contains(grid, proof.Judging) {
		t.Fatalf("the grid does not name the way of judging: %s", grid)
	}
	for name, c := range map[string]struct {
		bad  map[string]string
		grid string
		want model.Truth
	}{
		"as it was proven":           {bad, grid, model.TruthPass},
		"the pair changed since":     {with(bad, runAt, `"os":"linux"`, `"os":"darwin"`), grid, model.TruthNotRun},
		"by an older way of judging": {bad, strings.ReplaceAll(grid, proof.Judging, "judging-1"), model.TruthNotRun},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, root, ports := recordedProof{judge: "compare-write", good: good, bad: c.bad, grid: c.grid}.seeded(t)
			got, err := coreapi.ExplainRule(t.Context(), ports, root, "go.errors.1", coreapi.ExplainAsk{Contracts: ports.Schema})
			if err != nil || len(got.Rules) != 1 || len(got.Rules[0].Bindings) != 1 {
				t.Fatalf("explained %+v, %v", got, err)
			}
			if b := got.Rules[0].Bindings[0]; b.Proof != c.want {
				t.Errorf("the rule reads %q, want %q: %+v", b.Proof, c.want, b)
			}
		})
	}
}

// TestAnAnswerGragasComputesHasNoCase proves a rule a recorded run shows beside one that gragas answers itself. Risk: a
// rule no pair can prove gets a cell that says it was not run.
func TestAnAnswerGragasComputesHasNoCase(t *testing.T) {
	t.Parallel()
	_, root, ports := recordedProof{judge: "compare-write", tested: judgedBy(proof.Judging), good: storeExample(false, nil), bad: storeExample(true, nil),
		more: []model.Rule{rule("go.errors.2", "active", "gragas", "tracked-files")}}.seeded(t)
	got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cells) != 1 || !strings.HasPrefix(got.Cells[0].Binding, "go.errors.1#") || got.Cells[0].Result != model.TruthPass {
		t.Errorf("cells %+v, want the one of go.errors.1", got.Cells)
	}
	if said := proofSaid(got); !strings.Contains(said, "computed by gragas, no pair is run") || strings.Contains(said, "it was not run") {
		t.Errorf("the rule gragas answers is said to be not run, or not said to be computed: %s", said)
	}
}
