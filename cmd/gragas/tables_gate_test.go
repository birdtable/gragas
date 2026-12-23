package main

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestTablesAreHeldToTheirParentAndImports: validate and check run the
// contract with the parent and the imports over a rulebook kept as tables, and
// name the table the pin stands in.
// Risk: a rulebook moved to tables is no longer held to what it extends.
func TestTablesAreHeldToTheirParentAndImports(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	edit(t, dir, "rulebook.json", "{", `{"extends":[{"content_hash":"t2:`+strings.Repeat("a", 64)+`","other_rulebook":"house","version":"1.0.0"}],`+
		`"imports":[{"content_hash":"t2:`+strings.Repeat("b", 64)+`","other_rulebook":"web","takes":["part:ui"],"version":"2.0.0"}],`)
	edit(t, dir, "rulebook.json", `"kind": "base"`, `"kind": "overlay"`)
	commit()
	for _, command := range []string{"validate", "check"} {
		code, said := run(command)
		for _, want := range []string{"parent not fetched: house 1.0.0", "import not fetched: web 2.0.0"} {
			if code != 0 || !strings.Contains(said, want) {
				t.Errorf("gragas %s: exit %d, want the notice %q\n%s", command, code, want, said)
			}
		}
	}
}

// TestTablesBreakingAContractAreAFinding: what the contracts find over tables
// reaches the report.
// Risk: the contracts run and what they find is dropped.
func TestTablesBreakingAContractAreAFinding(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"gragas","description":"The checker.","hand_written_presets":false}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"rule_id":"base.general.1","n":1,"tool_id":"gragas","target":"source","entry":"base-general","severity":"error","rung":2,"run_point":"commit","tightens":"base.general.9","checker":"base-general"}`+"\n")
	code, said := run("validate")
	if want := "tightens names base.general.9, and this rulebook extends none"; code == 0 || !strings.Contains(said, want) {
		t.Errorf("gragas validate: exit %d, want the finding %q\n%s", code, want, said)
	}
}

func writeIn(t *testing.T, dir, name, body string) {
	t.Helper()
	if isRows(name) {
		writeRows(t, filepath.Join(dir, path.Dir(name)), map[string]string{path.Base(name): body})
		return
	}
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readIn(t *testing.T, dir, name string) string {
	t.Helper()
	if isRows(name) {
		return readRows(t, filepath.Join(dir, path.Dir(name)), path.Base(name))
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func edit(t *testing.T, dir, name, old, new string) {
	t.Helper()
	body := readIn(t, dir, name)
	if !strings.Contains(body, old) {
		t.Fatalf("%s does not hold %s:\n%s", name, old, body)
	}
	writeIn(t, dir, name, strings.Replace(body, old, new, 1))
}

func commitHead(t *testing.T, dir string) {
	t.Helper()
	configtest.MustGit(t, dir, nil, "add", "-A")
	configtest.MustGit(t, dir, nil, "commit", "-qm", "head")
}

// TestCheckJudgesAMendOfARefusedBase: a base the store refuses is not compared
// with, where HEAD loads, so the change that mends it passes; the lines of its
// history are still held.
// Risk: one bad merge stops every later change, the repair too; or a repair
// rewrites the history unseen.
func TestCheckJudgesAMendOfARefusedBase(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	rules, history := readIn(t, dir, "rules.jsonl"), readIn(t, dir, "history.jsonl")
	writeIn(t, dir, "rules.jsonl", rules+rules)
	// a line a union merge doubled, which the mend drops
	writeIn(t, dir, "history.jsonl", history+history)
	commit()
	writeIn(t, dir, "rules.jsonl", rules)
	writeIn(t, dir, "history.jsonl", history)
	commitHead(t, dir)
	if code, said := run("check"); code != 0 || !strings.Contains(said, "is refused") {
		t.Errorf("check over a mend: exit %d, want done with the notice\n%s", code, said)
	}
	lines := strings.SplitAfter(history, "\n")
	writeIn(t, dir, "history.jsonl", strings.Join(lines[1:], ""))
	commitHead(t, dir)
	if code, said := run("check"); code == 0 || !strings.Contains(said, "is removed or rewritten") {
		t.Errorf("check over a mend that drops a history line: exit %d, want the finding\n%s", code, said)
	}
}

// TestCheckOverAMoveOfFormHoldsHistoryAndFolder: the change that moves a
// rulebook from the old form to tables keeps every line of its history, and no
// book in a shallower folder takes its place.
// Risk: the move is the one change nothing is held across.
func TestCheckOverAMoveOfFormHoldsHistoryAndFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		base, says string
		head       func(string) string
	}{
		"the history kept":     {"", "in the old form", func(h string) string { return h }},
		"a history line gone":  {"", "is removed or rewritten", func(string) string { return "" }},
		"a shallower new book": {"sub", "so the old one is no longer judged", func(h string) string { return h }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, dir, run, commit := tablesProject(t)
			tables := readIn(t, dir, "rulebook.json")
			history := readIn(t, dir, "history.jsonl")
			if err := os.Remove(filepath.Join(dir, "rulebook.json")); err != nil {
				t.Fatal(err)
			}
			writeIn(t, dir, filepath.Join(c.base, "rulebook.yaml"), "never read: [\n")
			writeIn(t, dir, filepath.Join(c.base, "history.jsonl"), history)
			commit()
			if err := os.Remove(filepath.Join(dir, c.base, "rulebook.yaml")); err != nil {
				t.Fatal(err)
			}
			writeIn(t, dir, "rulebook.json", tables)
			writeIn(t, dir, "history.jsonl", c.head(history))
			commitHead(t, dir)
			code, said := run("check")
			if (code == 0) != (name == "the history kept") || !strings.Contains(said, c.says) {
				t.Errorf("check: exit %d, want %q\n%s", code, c.says, said)
			}
		})
	}
}

// TestAnImportedRuleOfATableIsBorrowed: rules.jsonl says a rule is imported,
// as rulebook.yaml's rules do, so a tightening of it passes as a tightening
// of a borrowed rule does, where the same tightening of the book's own rule
// is a finding.
// Risk: the move to tables makes every imported rule the book's own.
func TestAnImportedRuleOfATableIsBorrowed(t *testing.T) {
	t.Parallel()
	_, dir, run, _ := tablesProject(t)
	writeIn(t, dir, "tools.jsonl", `{"description":"The checker.","hand_written_presets":false,"tool_id":"gragas"}`+"\n")
	writeIn(t, dir, "bindings.jsonl", `{"entry":"base-general","n":1,"rule_id":"base.general.1","run_point":"commit","rung":2,"severity":"error","target":"source","tightens":"base.general.1","tool_id":"gragas"}`+"\n")
	const own = "this rulebook's own rule"
	if code, said := run("validate"); code == 0 || !strings.Contains(said, own) {
		t.Fatalf("an own rule tightened: exit %d, want the finding %q\n%s", code, own, said)
	}
	edit(t, dir, "rules.jsonl", `"origin":"authored"`, `"origin":"imported"`)
	if code, said := run("validate"); code != 0 {
		t.Errorf("an imported rule tightened: exit %d, want none\n%s", code, said)
	}
}
