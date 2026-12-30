package proof

import "slices"

// selectItems is what a run writes of how its tests were chosen, run and left out.
func selectItems() []itemRow {
	return []itemRow{
		{"tier-run", false, "", "test", map[string]recordKey{
			"tier": wordKey("fast", "land", "full", "release"), "chosen": listKey(), "all": listKey(), "ran": listKey(),
		}},
		{"planner-case", false, "", "test", map[string]recordKey{
			"condition": wordKey(plannerConditions()...), "full": flagKey(), "why": textKey(),
		}},
		{"run", false, "", "test", map[string]recordKey{
			"unit": textKey(), "tree": textKey(), "system": wordKey(runSystemNames()...), "admission": mayKey(flagKey()),
		}},
		// Why a unit was skipped may be empty or left out, which the judge says as a fault.
		{"skip", false, "", "test", map[string]recordKey{
			"unit": textKey(), "inputs": listKey(), "tree": textKey(), "why": mayKey(wordKey("unchanged", "tier", "")),
		}},
		{"oracle", false, "", "test", map[string]recordKey{
			"selector": digestKey(), "judged": digestKey(), "corpus": wholeKey(), "misses": wholeKey(),
		}},
		{"unseen-inputs", false, "", "test", map[string]recordKey{"unseen": listKey(), "chosen": listKey()}},
		{"selector-change", false, "", "test", map[string]recordKey{
			"changed": listKey(), "chosen": listKey(), "all": listKey(),
		}},
		{"unit", false, "", "test", map[string]recordKey{
			"unit": textKey(), "reused": flagKey(), "unseen_inputs": wholeKey(), "key": digestKey(), "recomputed": digestKey(),
		}},
		{"receipt", false, "", "test", map[string]recordKey{
			"page": textKey(), "check": textKey(), "closure": digestKey(), "now": digestKey(), "reused": flagKey(),
			"result": wordKey("pass", "fail"),
		}},
		{"attempt", false, "", "test", map[string]recordKey{
			"passed": wholeKey(), "failed": wholeKey(), "exit": wholeKey(), "class": textKey(), "rerun": flagKey(),
		}},
		{"release-run", false, "", "test", map[string]recordKey{"tag": textKey(), "full": flagKey()}},
		// What a release that did not run everything holds of an earlier verdict may be left out, which is a fault.
		{"release", true, "", "test", map[string]recordKey{
			"tag": textKey(), "full": flagKey(), "tree": textKey(), "plan": mayKey(digestKey()),
			"verdict_tree": mayKey(textKey()), "verdict_full": mayKey(flagKey()),
		}},
	}
}

// plannerConditions is what makes a planner run everything.
func plannerConditions() []string { return []string{"dirty", "range", "graph", "global", "unplaced"} }

// otherTree is whether an item of the record names another tree than the one the run was made on.
func (ask RecordedAsk) otherTree(r *Record) bool {
	for _, it := range r.Items {
		if slices.Contains([]string{"run", "skip", "release", "train", "tag"}, it.Name) && it.Values.Text("tree") != ask.Tree {
			return true
		}
	}
	return false
}
