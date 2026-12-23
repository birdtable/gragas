package main

import (
	"encoding/json"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestCheckSaysAKeptCommandWithALoginInWords: check over a branch made before
// the base ref's history began again names the commands to run again, and one
// that holds a login in words, on the screen and under --json.
//
// Risk: a login in the history is said by check.
func TestCheckSaysAKeptCommandWithALoginInWords(t *testing.T) {
	t.Parallel()
	const typed = "gragas rule new --statement 'See someone:zq12pw@host.example/r'"
	_, dir, run, commit := tablesProject(t)
	git := func(args ...string) { configtest.MustGit(t, dir, nil, args...) }
	commit()

	git("switch", "-q", "--create", "work")
	for _, statement := range []string{"Name it.", "Test it."} {
		if code, said := run("rule", "new", "--concern", "base.general", "--statement", statement, "--strength", "may", "--apply"); code != 0 {
			t.Fatalf("rule new: exit %d\n%s", code, said)
		}
	}
	lines := strings.Split(strings.TrimSpace(readIn(t, dir, "history.jsonl")), "\n")
	first, last := commandOf(t, lines[len(lines)-2]), commandOf(t, lines[len(lines)-1])
	edit(t, dir, "history.jsonl", last, typed)
	commitHead(t, dir)

	git("switch", "-q", "--create", "restarted", "base")
	writeIn(t, dir, "history.jsonl", `{"decision":"go-public","engine":"v1.0.0","entity":"history:history.jsonl","format":3,"ids_lock":"sha256:`+strings.Repeat("8", 64)+
		`","kind":"restart","number":1,"plan":"sha256:`+strings.Repeat("9", 64)+`","reason":"the book goes public","restarts":"sha256:`+strings.Repeat("6", 64)+
		`","tree":"sha256:`+strings.Repeat("7", 64)+`","when":"2026-02-01T00:00:00Z","who":"ada"}`+"\n")
	commit()
	git("switch", "-q", "work")

	for _, args := range [][]string{{"check"}, {"--json", "check"}} {
		code, said := run(args...)
		if want := "then run there " + first + " --apply; a command not shown, as it holds a login"; code == 0 || !strings.Contains(said, want) {
			t.Errorf("gragas %v: exit %d, want the finding with %q\n%s", args, code, want, said)
		}
		for _, part := range []string{"someone", "zq12pw", "not shown:"} {
			if strings.Contains(said, part) {
				t.Errorf("gragas %v says %q:\n%s", args, part, said)
			}
		}
	}
}

// commandOf is the command a line of the history names.
func commandOf(t *testing.T, line string) string {
	t.Helper()
	var entry struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(line), &entry); err != nil || entry.Command == "" {
		t.Fatalf("a line with no command (%v): %s", err, line)
	}
	return entry.Command
}
