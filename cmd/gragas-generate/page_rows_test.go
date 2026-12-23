package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/generate"
)

// TestAColumnTakenFromAPageQueryFailsTheCheck: the types of the page's rows are
// the columns the store gives. Risk: a query loses a column and the page reads
// it still, finding nothing.
// Holds web.states.9.
func TestAColumnTakenFromAPageQueryFailsTheCheck(t *testing.T) {
	t.Parallel()
	dir := copySchemas(t)
	queries := filepath.Join(dir, filepath.FromSlash(generate.PageQueriesFile))
	if err := os.MkdirAll(filepath.Dir(queries), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(sql string) {
		row := `{"description":"d","name":"terms","sql":"` + sql + `"}` + "\n"
		if err := os.WriteFile(queries, []byte(row), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("SELECT term_id AS slug, definition FROM terms")
	if code, _, errs := do("-C", dir); code != exitDone {
		t.Fatalf("generate: exit %d\n%s", code, errs)
	}
	if code, out, errs := do("--check", "-C", dir); code != exitDone {
		t.Fatalf("the control: exit %d\n%s%s", code, out, errs)
	}
	write("SELECT term_id AS slug FROM terms")
	code, out, _ := do("--check", "-C", dir)
	if code != exitFailed || !strings.Contains(out, "stale "+generate.PageRowsFile) {
		t.Errorf("exit %d, output %q, want a failure naming %s", code, out, generate.PageRowsFile)
	}
	write("SELECT no_such_column FROM terms")
	if code, _, errs := do("--check", "-C", dir); code == exitDone || !strings.Contains(errs, `"terms"`) {
		t.Errorf("exit %d, error %q, want a refusal naming the query", code, errs)
	}
}

// TestAPageQueryWithoutItsColumnOfWordsIsRefused: risk: the column is renamed
// and the page's types take any text for a standing.
func TestAPageQueryWithoutItsColumnOfWordsIsRefused(t *testing.T) {
	t.Parallel()
	dir := copySchemas(t)
	queries := filepath.Join(dir, filepath.FromSlash(generate.PageQueriesFile))
	if err := os.MkdirAll(filepath.Dir(queries), 0o755); err != nil {
		t.Fatal(err)
	}
	row := `{"description":"d","name":"marks","sql":"SELECT term_id AS id FROM terms"}` + "\n"
	if err := os.WriteFile(queries, []byte(row), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := do("-C", dir); code == exitDone || !strings.Contains(errs, `"mark"`) {
		t.Errorf("exit %d, error %q, want a refusal naming the column", code, errs)
	}
}
