package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheWorldReadsNoHistoryAndLoadsTheBook: the gate's own world, the one main
// wires, answers that it reads no history, never a nil port, and loads the
// book's rules.
func TestTheWorldReadsNoHistoryAndLoadsTheBook(t *testing.T) {
	t.Parallel()
	files := fixture(t)
	dir := testenv.TempDir(t)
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
}
