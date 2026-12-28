package proof_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestNarrowRunsTheFoldersThatHoldACaseAsked: go.a.1 and go.b.1 place two
// paths, so one folder holds both; go.c.1 places go.a.1's path, so it has a
// folder of its own. Held to go.a.1, the plan runs the first folder whole, as
// a run of every rule makes it, and leaves go.c.1; once go.a.1's cell is
// fresh it runs nothing, and a forced run runs the folder again. Risk: a case
// run beside other neighbours than a full run gives it, or a rule's run that
// runs the whole tool.
func TestNarrowRunsTheFoldersThatHoldACaseAsked(t *testing.T) {
	t.Parallel()
	var cases []proof.Case
	for _, c := range []struct{ rule, path string }{{"go.a.1", "a.go"}, {"go.b.1", "b.go"}, {"go.c.1", "a.go"}} {
		cases = append(cases, proof.Case{Rule: model.RuleID(c.rule),
			Binding: model.Binding{Tool: "lint", Target: "code", Key: c.rule, Rung: 3, Pair: 1, PairPath: c.path},
			Pair:    proof.Pair{Number: 1}})
	}
	jobs := []proof.Job{{Tool: "lint", Version: "1.0.0", Cases: cases}}
	asked := map[model.RuleID]bool{"go.a.1": true}
	for name, row := range map[string]struct {
		grid     []model.Cell
		force    bool
		run      []model.RuleID
		unproved int
	}{
		"no grid":              {run: []model.RuleID{"go.a.1", "go.b.1"}, unproved: 1},
		"every cell fresh":     {grid: proven(jobs)},
		"the rule's one fresh": {grid: proven(jobs)[:1], unproved: 2},
		"forced":               {grid: proven(jobs), force: true, run: []model.RuleID{"go.a.1", "go.b.1"}, unproved: 1},
	} {
		p := proof.Plan(jobs, row.grid, row.force)
		unproved, err := proof.Narrow(nil, &p, row.grid, asked, row.force)
		if err != nil {
			t.Fatal(err)
		}
		var run []model.RuleID
		for _, j := range p.Jobs {
			if len(j.Cases) != len(cases) {
				t.Errorf("%s: the job holds %d cases, want all %d, which its folders and keys are made of", name, len(j.Cases), len(cases))
			}
			for _, c := range j.Cases {
				if !c.Left {
					run = append(run, c.Rule)
				}
			}
		}
		if !slices.Equal(run, row.run) || unproved != row.unproved {
			t.Errorf("%s: runs %v with %d to prove, want %v with %d", name, run, unproved, row.run, row.unproved)
		}
	}
}
