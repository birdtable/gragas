package main

import (
	"strings"
	"testing"
)

// TestAStoreRefusalIsSaidOnOneLine: a row the store refuses is said with the
// store's words and the row's joined by a colon, by the command that writes
// and by the one that reads.
// Risk: the two are joined by a newline, which the output shows as a literal
// backslash-n.
func TestAStoreRefusalIsSaidOnOneLine(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	// The rule holds all a promotion needs, so that both commands reach the
	// load, and the tag lacks columns the store needs.
	for name, row := range map[string]string{
		"sources.jsonl":       `{"source_id":"s1","kind":"own-decision","title":"t","locator":"decision:d1"}`,
		"rule_sources.jsonl":  `{"rule_id":"base.general.1","source_id":"s1","backs":"statement","n":1}`,
		"example_pairs.jsonl": `{"rule_id":"base.general.1","number":1,"target":"go"}`,
		"decisions.jsonl":     `{"decision_id":"d1","text":"x","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"me","decided_on":"2026-12-01"}`,
		"tags.jsonl":          `{"tag_id":"t1"}`,
	} {
		writeIn(t, dir, name, row+"\n")
	}
	commit()
	const want = "the store refuses what it was handed: line 1 was not loaded, since a column that needs a value has none"
	for _, args := range [][]string{{"rule", "promote", "base.general.1", "--decision", "d1"}, {"validate"}} {
		code, said := run(args...)
		flat := strings.Join(strings.Fields(said), " ")
		if code == 0 || !strings.Contains(flat, want) || strings.Contains(said, `\n`) {
			t.Errorf("gragas %v: exit %d, want %q and no backslash-n\n%s", args, code, want, said)
		}
	}
}
