package link

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
)

// StandingRows are the rows rule_standing is read over, by table: what the
// view reads of each rule, its bindings and its pairs, and the standing facts
// of the grid and the chain. A column the view does not read holds a value the
// table takes, so nothing outside the standing can refuse the load.
//
// A rule whose status and strength cannot be held (a trial on a may, which
// goes to active at once; a status or a strength that is none of the known
// ones) is refused as invalid input, and the error names each.
func StandingRows(rules []model.Rule, grid model.Grid, chain model.Chain) (map[string][]any, error) {
	rows := map[string][]any{}
	add := func(table string, row map[string]any) { rows[table] = append(rows[table], row) }
	add("tools", map[string]any{"tool_id": "tool", "description": "-", "hand_written_presets": false})
	var refused []error
	for _, r := range rules {
		strength, err := heldStrength(r)
		if err != nil {
			refused = append(refused, err)
			continue
		}
		add("rules", map[string]any{"rule_id": r.ID, "statement": "-", "strength": strength, "status": r.Status, "origin": "authored"})
		pairs := map[int]bool{}
		for _, p := range r.Pairs {
			if p.Number > 0 && !pairs[p.Number] {
				pairs[p.Number] = true
				add("example_pairs", map[string]any{"rule_id": r.ID, "number": p.Number, "target": "source"})
			}
		}
		for i, b := range r.Bindings {
			// the view asks only whether the severity is off
			row := map[string]any{"rule_id": r.ID, "n": i + 1, "tool_id": "tool", "target": "source", "entry": strconv.Itoa(i + 1),
				"severity": model.SeverityError, "rung": b.Rung, "run_point": "commit"}
			if b.Severity == model.SeverityOff {
				row["severity"], row["reason"] = model.SeverityOff, "-"
			}
			if pairs[b.Pair] {
				row["pair"] = b.Pair
			}
			add("bindings", row)
		}
	}
	proven, blocked := StandingFacts(rules, grid, chain)
	for _, at := range proven {
		add("binding_proofs", map[string]any{"rule_id": at.Rule, "n": at.N})
	}
	for _, at := range blocked {
		add("blocked_bindings", map[string]any{"rule_id": at.Rule, "n": at.N})
	}
	return rows, errors.Join(refused...)
}

// heldStrength is the strength the rule's row holds, or why the rule has no
// standing. A proposed or retired rule stands as its status whatever its
// strength, so one the table would not take is written as a must.
func heldStrength(r model.Rule) (model.Strength, error) {
	known := r.Strength == model.Must || r.Strength == model.Should || r.Strength == model.May
	switch r.Status {
	case model.Retired, model.Proposed:
		if !known {
			return model.Must, nil
		}
		return r.Strength, nil
	case model.Active, model.Trial:
	default:
		return "", fmt.Errorf("rule %s: status %q is not one of proposed, trial, active, retired", r.ID, r.Status)
	}
	switch {
	case !known:
		return "", fmt.Errorf("rule %s: strength %q is not one of must, should, may", r.ID, r.Strength)
	case r.Strength == model.May && r.Status == model.Trial:
		return "", fmt.Errorf("rule %s: a trial on a may is refused: a may goes to active at once", r.ID)
	}
	return r.Strength, nil
}
