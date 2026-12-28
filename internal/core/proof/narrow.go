package proof

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// Narrow holds p, a plan over grid, to the folders that hold a case of the
// rules asked. A job's folders are made of all of its placed cases
// (batchesOf), so each folder that runs is the one a run of the whole job
// makes, and answers as it would there. A folder runs when it holds a case
// asked that has no fresh cell; every case of the others is Left, its cell
// kept as the grid has it, and a job with every case Left leaves the plan.
// It answers how many of the Left cases have no fresh cell: what a run of
// every rule still has to prove. force runs a folder whose cells are fresh,
// and leaves no other cell to prove.
func Narrow(say Say, p *Planned, grid []model.Cell, asked map[model.RuleID]bool, force bool) (int, error) {
	byKey := make(map[model.CellKey]model.Cell, len(grid))
	for _, c := range grid {
		byKey[c.Key()] = c
	}
	unproved := 0
	var jobs []Job
	for _, j := range p.Jobs {
		current, err := leave(say, &j, byKey, asked, force)
		if err != nil {
			return 0, err
		}
		for i, c := range j.Cases {
			if !c.Left {
				continue
			}
			if cell, ok := byKey[model.CellKey{Binding: BindingText(c.Binding.Ref(c.Rule)), ToolVersion: j.Version}]; ok {
				p.Kept = append(p.Kept, cell)
			}
			if !current[i] {
				unproved++
			}
		}
		if slices.ContainsFunc(j.Cases, func(c Case) bool { return !c.Left }) {
			jobs = append(jobs, j)
		}
	}
	p.Jobs = jobs
	return unproved, nil
}

// leave marks Left the cases of j that Narrow's run does not make, on a copy
// of j's cases, and answers which cases have a fresh cell, by their index;
// force runs a folder asked, fresh or not.
func leave(say Say, j *Job, byKey map[model.CellKey]model.Cell, asked map[model.RuleID]bool, force bool) ([]bool, error) {
	todo, at, unplaced, err := placements(say, *j, model.Link{})
	if err != nil {
		return nil, err
	}
	cases := slices.Clone(j.Cases)
	current := make([]bool, len(cases))
	for i, c := range cases {
		_, ok := fresh(byKey, *j, c)
		current[i] = ok
		// a case no folder holds runs, or is said, only when it is asked
		cases[i].Left = !asked[c.Rule]
	}
	for _, idx := range batchesOf(todo) {
		runs := slices.ContainsFunc(idx, func(k int) bool { return asked[cases[at[k]].Rule] && (force || !current[at[k]]) })
		for _, k := range idx {
			cases[at[k]].Left = !runs
		}
	}
	for i := range unplaced {
		cases[i].Left = !asked[cases[i].Rule]
	}
	j.Cases = cases
	return current, nil
}
