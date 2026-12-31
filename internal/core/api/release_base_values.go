package coreapi

// The examples of a base's rule lie near its limits, so one a line of change
// moved may no longer fit them. Such a rule is then proven at the value the
// base has, and it is said (docs/spec.md S4).

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// baseSetting is one value of one rule: a tool's key.
type baseSetting struct {
	rule      model.RuleID
	tool, key string
}

// baseValued is the Tree of a rulebook on a base where some of the base's
// values can be fallen back to: at is the same Tree holding those values.
type baseValued struct {
	port.Tree
	at     port.Tree
	values map[baseSetting]any
}

// fallbacks are the values a base's rules are proven at where their examples
// do not hold at the values of diffs, the rulebook's lines, over rows, the
// differences of its base, each as a difference that gives the rule that value.
// A setting the rows say was proven at another value falls back to that one.
func fallbacks(diffs []project.BaseDifference, rows []differenceRow, kept []model.Rule) []project.BaseDifference {
	proven := map[baseSetting]any{}
	for _, r := range rows {
		// the rows stand bottom up, so the last one of a setting says
		if r.Kind == project.DiffValue {
			proven[baseSetting{model.RuleID(r.Rule), r.Tool, r.Key}] = r.ProvenAt
		}
	}
	for _, d := range diffs {
		if d.Kind != project.DiffValue {
			continue
		}
		at := baseSetting{d.Rule, d.Tool, d.Key}
		if proven[at] == nil {
			proven[at] = d.Was
		}
	}
	var out []project.BaseDifference
	for at, value := range proven {
		if value != nil && slices.ContainsFunc(kept, func(r model.Rule) bool { return r.ID == at.rule }) {
			out = append(out, project.BaseDifference{Rule: at.rule, Kind: project.DiffValue, Tool: at.tool, Key: at.key, Is: value})
		}
	}
	return out
}

// markAtBase gives each case of jobs whose setting has a value to fall back to
// that case as it stands at it, built as jobs were.
func markAtBase(ctx context.Context, p port.Ports, root model.Root, say proof.Say, jobs []proof.Job) error {
	tree, ok := p.Tree.(baseValued)
	if !ok {
		return nil
	}
	versions := map[string][]string{}
	for _, j := range jobs {
		if !slices.Contains(versions[j.Tool], j.Version) {
			versions[j.Tool] = append(versions[j.Tool], j.Version)
		}
	}
	p.Tree = tree.at
	in, err := readBook(ctx, p, root, say)
	if err != nil {
		return fmt.Errorf("read the rulebook at the base's values: %w", err)
	}
	other, _, err := jobsNow(ctx, p, root, in.rep, versions)
	if err != nil {
		return fmt.Errorf("plan the cases at the base's values: %w", err)
	}
	at := map[caseAt]*proof.AtBase{}
	for _, j := range other {
		for _, c := range j.Cases {
			at[whichCase(j, c)] = &proof.AtBase{Job: j, Case: c}
		}
	}
	for _, j := range jobs {
		for i, c := range j.Cases {
			if _, has := tree.values[baseSetting{c.Rule, c.Binding.Tool, c.Binding.Key}]; has {
				j.Cases[i].AtBase = at[whichCase(j, c)]
			}
		}
	}
	return nil
}

// caseAt is which case of which run a case is, whatever value its binding
// gives, as the key of its cell changes with the value, and whatever level it
// is run at.
type caseAt struct {
	tool, version string
	rule          model.RuleID
	target        model.TargetType
	key           string
	pair          int
}

func whichCase(j proof.Job, c proof.Case) caseAt {
	return caseAt{j.Tool, j.Version, c.Rule, c.Binding.Target, c.Binding.Key, c.Pair.Number}
}

// cellKey is the key of the cell of c in j.
func cellKey(j proof.Job, c proof.Case) model.CellKey {
	return model.CellKey{Binding: proof.BindingText(c.Binding.Ref(c.Rule)), ToolVersion: j.Version}
}

// provenAtBase are the settings of jobs whose cell of cells was made at the
// base's value, each with that value.
func provenAtBase(tree port.Tree, jobs []proof.Job, cells []model.Cell) map[baseSetting]any {
	valued, ok := tree.(baseValued)
	if !ok {
		return nil
	}
	inputs := map[model.CellKey]model.Digest{}
	for _, c := range cells {
		inputs[c.Key()] = c.Inputs
	}
	out := map[baseSetting]any{}
	for _, j := range jobs {
		for _, level := range levelsOf(j) {
			j.Level = level
			for _, c := range j.Cases {
				if c.AtBase != nil && inputs[cellKey(j, c)] == proof.AtBaseInputs(j, c) {
					at := baseSetting{c.Rule, c.Binding.Tool, c.Binding.Key}
					out[at] = valued.values[at]
				}
			}
		}
	}
	return out
}

// levelsOf is the job's level, or either for a job that has none of its own.
func levelsOf(j proof.Job) []model.Level {
	if j.Level == "" {
		return []model.Level{model.Isolated, model.Sandboxed}
	}
	return []model.Level{j.Level}
}

// provenSaid is a line for each setting of proven, saying the value its rule's
// examples held at, in the order of the rules and keys.
func provenSaid(proven map[baseSetting]any) []string {
	var out []string
	for at, value := range proven {
		raw, err := json.Marshal(value)
		if err != nil {
			raw = []byte("the base's value")
		}
		out = append(out, fmt.Sprintf("%s: the examples do not hold at the changed %s of %s, so it is proven at the base's: %s", at.rule, at.key, at.tool, raw))
	}
	slices.Sort(out)
	return out
}

// atBaseSaid is provenSaid as the lines a release's plan tells.
func atBaseSaid(proven map[baseSetting]any) []project.Said {
	var out []project.Said
	for _, line := range provenSaid(proven) {
		out = append(out, func(say func(string) string) string { return say(line) })
	}
	return out
}

// madeAtBase is the cell a case that failed gets where it passes at the base's
// value: the key of its own binding, and what both values key it by.
type madeAtBase struct {
	key    model.CellKey
	inputs model.Digest
}

// atBaseRuns are the jobs that run the cases of jobs which failed, per failed,
// at the values of their base, and what each cell of them that passes there
// stands for, by its key.
func atBaseRuns(jobs []proof.Job, failed map[model.CellKey]bool) ([]proof.Job, map[model.CellKey]madeAtBase) {
	var again []proof.Job
	made := map[model.CellKey]madeAtBase{}
	added := map[model.CellKey]bool{}
	for _, j := range jobs {
		for _, c := range j.Cases {
			key := cellKey(j, c)
			if c.Left || c.AtBase == nil || !failed[key] {
				continue
			}
			// a job is run once, with every case its folders are shared with
			other := c.AtBase.Job
			other.Level = j.Level
			made[cellKey(other, c.AtBase.Case)] = madeAtBase{key, proof.AtBaseInputs(j, c)}
			if first := cellKey(other, other.Cases[0]); !added[first] {
				added[first] = true
				again = append(again, other)
			}
		}
	}
	return again, made
}

// fallBack is ran, the cells of the run req asked, with each failed case that
// has a base's value run at it: one that passes there keeps that cell, keyed
// by both values. A case that fails there too, or that cannot be run, keeps
// its failure. named are what the run said of further bad examples, returned
// without what it said of a rule whose failed cases all passed at the base's.
func fallBack(ctx context.Context, p port.Ports, req proof.Request, ran []model.Cell, named []model.GateFinding) ([]model.Cell, []model.GateFinding, error) {
	failed := map[model.CellKey]bool{}
	for _, c := range ran {
		failed[c.Key()] = c.Result == model.TruthFail
	}
	again, made := atBaseRuns(req.Jobs, failed)
	if len(again) == 0 {
		return ran, named, nil
	}
	asked := req.Jobs
	req.Jobs, req.Judged, req.Named = again, nil, nil
	there, err := proof.RunHeld(ctx, p, req)
	if err != nil {
		return nil, nil, fmt.Errorf("run the failed examples at the base's values: %w", err)
	}
	held := map[model.CellKey]model.Cell{}
	for _, c := range there {
		if at, ok := made[c.Key()]; ok && c.Result == model.TruthPass {
			c.Binding, c.Inputs = at.key.Binding, at.inputs
			held[at.key] = c
		}
	}
	out := slices.Clone(ran)
	for i, c := range out {
		if at, ok := held[c.Key()]; ok {
			out[i] = at
		}
	}
	return out, unhealed(named, asked, failed, held), nil
}

// unhealed is named without the findings of a rule of a job of jobs that had a
// failed case held by another cell and none left failing.
func unhealed(named []model.GateFinding, jobs []proof.Job, failed map[model.CellKey]bool, held map[model.CellKey]model.Cell) []model.GateFinding {
	healed := map[string]bool{}
	for _, j := range jobs {
		for _, c := range j.Cases {
			key := cellKey(j, c)
			if !failed[key] {
				continue
			}
			// how a finding of the case starts
			start := fmt.Sprintf("%s %s: %s pair ", j.Tool, j.Version, c.Rule)
			_, ok := held[key]
			if was, seen := healed[start]; !seen || was {
				healed[start] = ok
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(named), func(f model.GateFinding) bool {
		for start, ok := range healed {
			if ok && strings.HasPrefix(f.Msg, start) {
				return true
			}
		}
		return false
	})
}
