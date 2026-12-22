package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas/internal/config"
)

// TestTheWorldLoadsARulebookKeptInTables: the gate reads a rulebook in tables
// through the store its own world wires, so a listed name is looked for in it
// too. Planted failure: world's Store left out, which panics on the nil
// interface.
func TestTheWorldLoadsARulebookKeptInTables(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"rulebook.jsonl": `{"checker_proof":null,"checker_second_reviewer":false,"contract":2,"contribution":"proposals","decision_required":true,"docs_url":null,` +
			`"kind":"base","language":"en","licence_checker_code":null,"licence_presets":"MIT","licence_rules":"CC-BY-4.0","name":"demo","reasoning_words":0,` +
			`"review_days":90,"rule_file_dimensions":["part"],"statement_words":0,"trial_releases":3,"version":"1.0.0"}` + "\n",
		"history.jsonl": "",
		"rules.jsonl":   `{"origin":"authored","review_by":"2027-03-01","rule_id":"base.errors.1","statement":"Return the error.","status":"active","strength":"must"}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, done := world(config.Config{})
	t.Cleanup(func() {
		if err := done(); err != nil {
			t.Error(err)
		}
	})
	r, err := load(t.Context(), p, dir, "")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(r.Book.Rules) != 1 {
		t.Errorf("the load read %d rules, want 1; findings %v", len(r.Book.Rules), r.Findings)
	}
}
