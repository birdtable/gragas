package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readAll(t *testing.T, dir string) map[string]string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(b)
	}
	return out
}

// The tables are written one file each, sorted by key, and a load followed by a
// write gives the same bytes in every file. A name or a query that looks like
// SQL is a value, and the tables it came from are unharmed.
// Risk: a key reorders between loads so a diff is not line-local, a row is lost
// in the round, or data reaches SQL as text.
func TestTheTablesRoundTripToTheSameBytesFilePerTable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	hostile := "x'); DROP TABLE tags; --"
	mustExec(ctx, t, s.db, `INSERT INTO tags VALUES ('technology:odd', 'technology', ?)`, hostile)
	mustExec(ctx, t, s.db, `INSERT INTO saved_queries VALUES ('why', 'what applies', 'SELECT 1')`)
	mustExec(ctx, t, s.db, `INSERT INTO settings (size_guard) VALUES ('64MB')`)
	mustExec(ctx, t, s.db, `INSERT INTO tag_relations VALUES ('kind:cli', 'technology:go', 'implies')`)
	mustExec(ctx, t, s.db, `INSERT INTO tag_matchers (tag_id, matcher_kind, name) VALUES ('kind:cli', 'declared', 'cli')`)
	mustExec(ctx, t, s.db, `INSERT INTO rulebook (rule_file_dimensions) VALUES (['kind', 'technology'])`)
	first := t.TempDir()
	if err := s.WriteTables(ctx, first); err != nil {
		t.Fatal(err)
	}
	want := readAll(t, first)
	for _, f := range []string{"dimensions", "tags", "tag_relations", "tag_matchers", "saved_queries", "settings", "scopes", "scope_tags", "rulebook"} {
		if want[f+".jsonl"] == "" {
			t.Errorf("no %s.jsonl was written", f)
		}
	}

	if first, _, _ := strings.Cut(want["tags.jsonl"], "\n"); !strings.Contains(first, `"tag_id":"file:generated"`) {
		t.Errorf("tags.jsonl does not start at the least key: %s", first)
	}

	again, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := again.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, id := range []string{"r1", "r2", "r3"} {
		mustExec(ctx, t, again.db, `INSERT INTO rules (rule_id, statement, strength, status, origin, definition, pros, cons) VALUES (?, 's', 'must', 'active', 'authored', 'd', [], [])`, id)
	}
	if err := again.LoadTables(ctx, first); err != nil {
		t.Fatal(err)
	}
	second := t.TempDir()
	if err := again.WriteTables(ctx, second); err != nil {
		t.Fatal(err)
	}
	got := readAll(t, second)
	if len(got) != len(want) {
		t.Errorf("wrote %d files, want %d", len(got), len(want))
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s changed in the round:\nwant %q\ngot  %q", name, w, got[name])
		}
	}
	if n := column(ctx, t, again.db, `SELECT description FROM tags WHERE tag_id = 'technology:odd'`); len(n) != 1 || n[0] != hostile {
		t.Errorf("the hostile description came back as %v", n)
	}
	if n := column(ctx, t, again.db, `SELECT count(*)::VARCHAR FROM tags`); n[0] != "5" {
		t.Errorf("tags holds %v rows, want 5", n)
	}
}

// A file with a field the row does not name, or two values on a line, is refused.
// Risk: a typo in a rulebook is read as a row with the field dropped.
func TestATableFileWithAnUnknownFieldOrTwoValuesIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, line := range map[string]string{
		"an unknown field": `{"dimension_id":"a","description":"d","is_required":false,"colour":"red"}`,
		"two values":       `{"dimension_id":"a","description":"d","is_required":false} {"dimension_id":"b"}`,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "dimensions.jsonl"), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.LoadTables(ctx, dir); err == nil {
			t.Errorf("%s was loaded", name)
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}
}

// A table with no rows leaves no file, so rows removed from a table do not come
// back at the next load.
// Risk: the old file stays when a table is emptied, and its rows are loaded again.
func TestAnEmptiedTableLeavesNoFileAndNoRowsComeBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	dir := t.TempDir()
	if err := s.WriteTables(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scope_tags.jsonl")); err != nil {
		t.Fatalf("scope_tags.jsonl was not written: %v", err)
	}
	mustExec(ctx, t, s.db, `DELETE FROM scope_tags`)
	if err := s.WriteTables(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scope_tags.jsonl")); !os.IsNotExist(err) {
		t.Errorf("scope_tags.jsonl is still there: %v", err)
	}
	again, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := again.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := again.LoadTables(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if n := column(ctx, t, again.db, `SELECT count(*)::VARCHAR FROM scope_tags`); n[0] != "0" {
		t.Errorf("%s scope tags came back", n[0])
	}
}

// A line the writer would write differently, or a key out of order, is refused
// rather than loaded and silently rewritten.
// Risk: a hand edit or a merge reorders, re-cases or re-escapes a file at the
// next write, so a diff is not what was reviewed.
func TestALineTheWriterWouldRewriteIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const a = `{"dimension_id":"a","description":"d","is_required":false}`
	const b = `{"dimension_id":"b","description":"d","is_required":false}`
	for name, content := range map[string]string{
		"rows out of key order": b + "\n" + a + "\n",
		"a repeated key":        a + "\n" + a + "\n",
		"another field order":   `{"description":"d","dimension_id":"a","is_required":false}` + "\n",
		"another case":          `{"DIMENSION_ID":"a","description":"d","is_required":false}` + "\n",
		"an escape":             `{"dimension_id":"\u0061","description":"d","is_required":false}` + "\n",
		"a missing field":       `{"dimension_id":"a","description":"d"}` + "\n",
		"spacing":               `{"dimension_id": "a","description":"d","is_required":false}` + "\n",
		"a CRLF":                a + "\r\n",
		"no final newline":      a,
		"invalid UTF-8":         "{\"dimension_id\":\"a\xff\",\"description\":\"d\",\"is_required\":false}\n",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "dimensions.jsonl"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.LoadTables(ctx, dir); err == nil {
			t.Errorf("%s was loaded", name)
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dimensions.jsonl"), []byte(a+"\n"+b+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := s.LoadTables(ctx, dir); err != nil {
		t.Errorf("the writer's own form was refused: %v", err)
	}
}

// A line past the cap is refused before it is read whole.
// Risk: a file with no newline, or a runaway line, is held in memory entire.
func TestALineLongerThanTheCapIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir := t.TempDir()
	long := `{"dimension_id":"a","description":"` + strings.Repeat("x", maxLine) + `","is_required":false}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "dimensions.jsonl"), []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := s.LoadTables(ctx, dir); !errors.Is(err, errLineTooLong) {
		t.Errorf("a line past the cap gave %v, want errLineTooLong", err)
	}
}
