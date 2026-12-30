package main

import (
	"strings"
	"testing"
)

// TestMinEngineAloneAsksForNoProof: check of a rulebook whose tested set is
// min_engine alone, with a binding and no cell, has no proof finding.
// Risk: a release that says which gragas reads it is red for want of proof.
func TestMinEngineAloneAsksForNoProof(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"gragas","description":"The checker.","hand_written_presets":false}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"gragas","target":"source","entry":"base-general","severity":"error","rung":2,"run_point":"commit"}`+"\n")
	edit(t, dir, "rulebook.json", `"min_engine": "0.13.0"`, `"min_engine": "0.2.0"`)
	commit()
	if code, said := run("check"); !strings.Contains(said, " 0 proof findings") {
		t.Errorf("gragas check: exit %d, want no proof finding\n%s", code, said)
	}
}
