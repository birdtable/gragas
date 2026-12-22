package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// failingHistory is a History whose Base answers err.
type failingHistory struct {
	port.History
	err error
}

func (h failingHistory) Base(context.Context, model.Root, string, string) (string, error) {
	return "", h.err
}

// TestThePublishedPageNamesNoFolderOfAGitError: where git cannot count the
// releases of a rule on trial, the page says so in the engine's words.
// Risk: a published folder names a path of the machine that wrote it.
func TestThePublishedPageNamesNoFolderOfAGitError(t *testing.T) {
	t.Parallel()
	w, root, dir := explorerBook(t)
	w.Assets = builtFor(w.Assets, "v1.2.3")
	rules := filepath.Join(dir, "rules.jsonl")
	data, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	trial := strings.Replace(string(data), `"status":"proposed"`, `"status":"trial"`, 1)
	if trial == string(data) {
		t.Fatalf("no proposed rule to put on trial:\n%s", data)
	}
	if err := os.WriteFile(rules, []byte(trial), 0o600); err != nil {
		t.Fatal(err)
	}
	const folder = "folder-below-the-root"
	for want, cause := range map[string]error{
		"git did not answer for the repository's history": port.ErrUnavailable,
		"git holds no such commit here":                   port.ErrNoRev,
	} {
		w.History = failingHistory{w.History, fmt.Errorf("open %s: %w", filepath.Join(dir, folder), cause)}
		out := t.TempDir()
		if _, err := export(t, w, root, "iframe", out); err != nil {
			t.Fatalf("%s: %v", want, err)
		}
		rows := outFile(t, out, "rows.json")
		if !strings.Contains(rows, want) || strings.Contains(rows, folder) {
			t.Errorf("the page does not say %q, or names the folder:\n%s", want, rows)
		}
	}
}
