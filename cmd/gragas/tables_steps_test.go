package main

import (
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestARuleLivesItsLifeInTables: in a rulebook of tables a rule is written,
// edited, put on trial, released, made active, bound and unbound by hand and
// retired, and validate is green over what the commands leave.
// Risk: each command passes alone and the next one cannot read what it wrote.
func TestARuleLivesItsLifeInTables(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	const id = "base.general.1"
	must := func(want string, args ...string) {
		t.Helper()
		code, said := run(args...)
		if code != 0 || !strings.Contains(said, want) {
			t.Fatalf("gragas %v: exit %d, want %q\n%s", args, code, want, said)
		}
	}
	green := func() {
		t.Helper()
		commit()
		must("", "validate")
	}
	must("", "rule", "edit", id, "--statement", "Say why it is so.", "--apply")
	writeIn(t, dir, "sources.jsonl", `{"source_id":"house","kind":"own-decision","title":"House","locator":"why"}`+"\n")
	writeIn(t, dir, "rule_sources.jsonl", `{"rule_id":"base.general.1","n":1,"source_id":"house","backs":"statement"}`+"\n")
	writeIn(t, dir, "example_pairs.jsonl", `{"rule_id":"base.general.1","number":1,"target":"source"}`+"\n")
	writeIn(t, dir, "decisions.jsonl", `{"decision_id":"why","title":"Why","text":"Reasons are kept.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"a","decided_on":"2026-11-01"}`+"\n")
	must("", "validate", "--apply") // the hand's rows, in their canonical form
	green()
	must("", "rule", "promote", id, "--decision", "why", "--apply")
	green()
	if code, said := run("rule", "promote", id, "--decision", "why", "--apply"); code == 0 || !strings.Contains(said, "no release tag") {
		t.Fatalf("a trial no release holds: exit %d\n%s", code, said)
	}
	configtest.MustGit(t, dir, nil, "tag", "v0.1.0")
	must("", "rule", "promote", id, "--decision", "why", "--apply")
	green()
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"review","description":"A reader.","hand_written_presets":false}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"review","target":"source","entry":"Does it say why?","severity":"warning","rung":6,"run_point":"review","pair":1}`+"\n")
	must("", "validate", "--apply")
	green()
	writeIn(t, dir, "bindings.jsonl", "")
	green()
	must("", "rule", "demote", id, "--reason", "no reader holds it", "--apply")
	green()
	must("", "rule", "retire", id, "--apply")
	green()
}
