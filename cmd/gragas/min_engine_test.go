package main

import (
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMinEngineAloneAsksForNoProof: check of a rulebook whose tested set is
// min_engine alone, with a binding and no cell, has no proof finding, kept as
// tables and as YAML.
// Risk: a release that says which gragas reads it is red for want of proof.
func TestMinEngineAloneAsksForNoProof(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"gragas","description":"The checker.","hand_written_presets":false}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"gragas","target":"source","entry":"base-general","severity":"error","rung":2,"run_point":"commit"}`+"\n")
	edit(t, dir, "rulebook.json", `"min_engine": "0.13.0"`, `"min_engine": "0.2.0"`)
	commit()
	if code, said := run("check"); !strings.Contains(said, " 0 proof findings") {
		t.Errorf("gragas check over tables: exit %d, want no proof finding\n%s", code, said)
	}

	yaml := t.TempDir()
	for name, body := range map[string]string{
		"rulebook.yaml":                 realIdentity + "tested:\n  min_engine: 0.2.0\n",
		"structure.yaml":                realStructure,
		"language/go/rules/errors.yaml": realRules + "    bindings:\n      - {tool: gragas, target: source, key: errors, severity: error, rung: 2, run_point: commit}\n",
	} {
		writeIn(t, yaml, name, body)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.email=a@example.com", "-c", "user.name=a", "commit", "-qm", "state"}, {"branch", "base"}} {
		configtest.MustGit(t, yaml, nil, args...)
	}
	cfg := lockConfig(t)
	cfg.Settings.Programs.Git = configtest.Git(t)
	cfg.BaseRef = "base"
	if _, code, said := loadsOf(t, cfg, yaml, "check"); !strings.Contains(said, " 0 proof findings") {
		t.Errorf("gragas check over YAML: exit %d, want no proof finding\n%s", code, said)
	}
}
