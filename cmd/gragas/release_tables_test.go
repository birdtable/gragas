package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAReleaseOfARulebookKeptAsTablesHoldsItsTableFiles: the release folder of
// a rulebook kept as tables holds each of its table files, the rulebook table
// at the release's version, and a changed rule line changes the fingerprint.
// Risk: a reader of the release finds no rules in it, or two releases whose
// rules differ have one fingerprint.
func TestAReleaseOfARulebookKeptAsTablesHoldsItsTableFiles(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	// no proof runs here, so the oldest engine is the one the rulebook claims
	writeIn(t, dir, "rulebook.jsonl", strings.Replace(readIn(t, dir, "rulebook.jsonl"), "{", `{"min_engine":"1.0.0",`, 1))
	commit()
	release := func(args ...string) (string, string) {
		t.Helper()
		out := t.TempDir()
		code, said := run(append([]string{"release", "--releases", out}, args...)...)
		// a dry run ends 6: it declines to change anything
		if code != 0 && (len(args) > 0 || code != 6) {
			t.Fatalf("gragas release: exit %d\n%s", code, said)
		}
		return out, said
	}
	printed := func(said string) string {
		t.Helper()
		for line := range strings.Lines(said) {
			if at := strings.TrimSpace(line); strings.HasPrefix(at, "t2:") {
				return at
			}
		}
		t.Fatalf("no fingerprint in\n%s", said)
		return ""
	}
	_, first := release()
	_, again := release()
	if printed(first) != printed(again) {
		t.Errorf("two runs, two fingerprints:\n%s%s", printed(first), printed(again))
	}
	rules := readIn(t, dir, "rules.jsonl")
	edit(t, dir, "rules.jsonl", "Say why.", "Say why not.")
	_, changed := release()
	if printed(first) == printed(changed) {
		t.Errorf("a changed rule line kept the fingerprint %s", printed(first))
	}
	writeIn(t, dir, "rules.jsonl", rules)

	out, _ := release("--apply")
	folders, err := os.ReadDir(out)
	if err != nil || len(folders) != 1 {
		t.Fatalf("the releases folder holds %d entries (%v), want the one version", len(folders), err)
	}
	version := folders[0].Name()
	folder := filepath.Join(out, version)
	if got := readIn(t, folder, "rules.jsonl"); got != rules {
		t.Errorf("the released rules.jsonl:\n%swant the rulebook's:\n%s", got, rules)
	}
	if got := readIn(t, folder, "rulebook.jsonl"); !strings.Contains(got, `"version":"`+version+`"`) {
		t.Errorf("the released rulebook.jsonl is not at %s:\n%s", version, got)
	}
}
