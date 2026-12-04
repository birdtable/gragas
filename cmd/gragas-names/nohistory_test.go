package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheWorldLoadsABookThatLeavesRulesJSONOutOfCommittedGenerated: the load
// weighs a committed_generated without rules.json against the tracked files
// through the History port. The gate's own world, the one main wires, answers
// that it reads no history, never a nil port: the book loads with its rules,
// and the load says in a notice that the list was not weighed. Planted
// failure: world's History left out, which panics on the nil interface.
func TestTheWorldLoadsABookThatLeavesRulesJSONOutOfCommittedGenerated(t *testing.T) {
	t.Parallel()
	const identity = "rulebook.yaml"
	files := replaced(t, fixture(t), identity, "committed_generated: [ids.lock, rules.json]", "committed_generated: [ids.lock]")
	dir := t.TempDir()
	for p, text := range files {
		at := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, done := world(config.Config{})
	t.Cleanup(func() {
		if err := done(); err != nil {
			t.Error(err)
		}
	})
	if _, err := p.History.Files(t.Context(), "", ""); !errors.Is(err, port.ErrUnavailable) {
		t.Fatalf("the world's History.Files: %v, want port.ErrUnavailable", err)
	}
	r, err := load(t.Context(), p, dir, "")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(r.Book.Rules) == 0 {
		t.Fatal("the load read no rule")
	}
	for _, n := range r.Notices {
		if strings.Contains(n.Msg, "committed_generated was not weighed against the tracked files") {
			return
		}
	}
	t.Errorf("no notice says committed_generated was not weighed: %v", r.Notices)
}
