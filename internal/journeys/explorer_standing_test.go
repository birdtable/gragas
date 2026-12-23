package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// standinBook is a table rulebook with one active rule for each of values,
// go.errors.1 first, each bound to the standin's one entry at its value. No
// command binds a rule of a rulebook, so the pairs and the bindings are
// written into the rule's line.
func standinBook(t *testing.T, values ...string) (dir string, env map[string]string) {
	t.Helper()
	dir, env = docsBook(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	add := func(table, row string) {
		old, err := os.ReadFile(filepath.Join(dir, table))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		write(t, dir, table, string(old)+row+"\n")
	}
	add("tools.jsonl", `{"description":"a stand-in","hand_written_presets":false,"tool_id":"standin"}`)
	for i, value := range values {
		id := "go.errors." + string(rune('1'+i))
		if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic, "+value+".", "--apply"); r.code != 0 {
			t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		editRule(t, dir, id, map[string]any{
			"status": "active",
			"pairs":  []map[string]any{{"number": 1, "target": "source"}},
			"bindings": []map[string]any{{
				"tool": "standin", "target": "source", "entry": "no-bad", "value": json.RawMessage(value),
				"severity": "error", "rung": 0, "run_point": "push", "pair": 1, "pair_path": "src/x.txt",
			}},
		})
	}
	return dir, env
}

// standingPage is the standalone page gragas explorer writes of dir.
func standingPage(t *testing.T, dir string, env map[string]string) string {
	t.Helper()
	ends(t, "explorer", standinRun(t, dir, env, "explorer", "--packaging", "standalone", "--out", "site"), 0, "done")
	return read(t, dir, "site/index.html")
}

// Risk: a page that reads every enforced rule as planned, with no error,
// because nothing handed its rows what the proof grid proves.
func TestExplorerShowsARecordedPassAsEnforced(t *testing.T) {
	t.Parallel()
	dir, env := standinBook(t, "true")
	serveProof(t, dir, env["GRAGAS_CONFIG"], "BAD\n", func(args ...string) result { return run(t, dir, env, args...) })
	before := standingPage(t, dir, env)
	ends(t, "prove", run(t, dir, env, "prove", "--apply"), 0, "done")
	after := standingPage(t, dir, env)
	if strings.Contains(before, "enforced") || !strings.Contains(after, "enforced") {
		t.Errorf("enforced before the proof %t, after %t:\n%s", strings.Contains(before, "enforced"), strings.Contains(after, "enforced"), after)
	}
}

// Risk: a binding in an open conflict whose page shows no mark, so a reader
// takes its check for one that holds.
func TestExplorerMarksABindingInAnOpenConflictBlocked(t *testing.T) {
	t.Parallel()
	dir, env := standinBook(t, "true")
	if page := standingPage(t, dir, env); strings.Contains(page, "blocked\"") {
		t.Errorf("one binding is marked blocked:\n%s", page)
	}
	dir, env = standinBook(t, "true", "false")
	if page := standingPage(t, dir, env); !strings.Contains(page, "blocked\"") {
		t.Errorf("two values of one entry mark nothing blocked:\n%s", page)
	}
}

// Risk: a page that lists no release for a rule on trial when git could not
// be asked, or one that carries git's own output to its readers.
func TestExplorerSaysInItsOwnWordsThatGitFailed(t *testing.T) {
	t.Parallel()
	dir, env := standinBook(t, "true")
	editRule(t, dir, "go.errors.1", map[string]any{"status": "trial"})
	write(t, dir, ".git/HEAD", "")
	ends(t, "explorer", crashRun(t, dir, env, []string{"-git-fails", "fatal: planted words"}, "explorer", "--packaging", "standalone", "--out", "site"), 0, "done")
	page := read(t, dir, "site/index.html")
	if !strings.Contains(page, "git did not answer for the repository's history; gragas query says why") || strings.Contains(page, "planted words") {
		t.Errorf("the page of a git that failed:\n%s", page)
	}
}
