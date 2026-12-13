package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// whoOf is the who of the one line of a history file, or fails the test.
func whoOf(t *testing.T, history string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(history), "\n")
	if len(lines) != 1 {
		t.Fatalf("history.jsonl holds %d lines, want 1:\n%s", len(lines), history)
	}
	_, after, ok := strings.Cut(lines[0], `"who":"`)
	if !ok {
		t.Fatalf("the line names no who: %s", lines[0])
	}
	who, _, _ := strings.Cut(after, `"`)
	return who
}

// TestInitRecordsItsOwnCommandPathAsWhoAndAsksGitForNoOne:
// the line init writes names the command's path, with a repository that can
// name nobody. Planted break: init handing in no who (the run ends on a
// refusal), its leaf name (init) or git's identity.
func TestInitRecordsItsOwnCommandPathAsWhoAndAsksGitForNoOne(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "x"}, "init", "--kind", "rulebook", "--name", "demo", "--owner", "team-a", "--apply")
	j.sc.out.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/history.schema.json")
	j.sc.out.SeedRepo(j.root, porttest.Repo{})
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d, word %q, said %q; want done", code, j.sc.closing(), sayOf(j))
	}
	h, _ := j.sc.out.File(j.root, "history.jsonl")
	if who := whoOf(t, h); who != "gragas init" {
		t.Errorf("init records %q as who, want %q", who, "gragas init")
	}
}
