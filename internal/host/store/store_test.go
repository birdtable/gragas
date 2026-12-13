package store

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// files reads every file under dir, by path.
func files(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[rel] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTheRulebookCopyRoundTripsToTheSameBytes: the 1,141 rules in 165 files
// are read with read_json into the tables and written back with COPY TO
// (FORMAT json), and every file is the same bytes.
// Risk: a store that reorders, reformats or drops a rule on the way back.
func TestTheRulebookCopyRoundTripsToTheSameBytes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Load(ctx, "testdata/rulebook"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Count(ctx); err != nil || n != 1141 {
		t.Fatalf("%d rules read, want 1141", n)
	}
	out := t.TempDir()
	if err := s.Write(ctx, out); err != nil {
		t.Fatal(err)
	}
	want, got := files(t, "testdata/rulebook"), files(t, out)
	if len(want) != 165 || len(got) != len(want) {
		t.Fatalf("%d files in, %d written, want 165", len(want), len(got))
	}
	for name, b := range want {
		if !bytes.Equal(b, got[name]) {
			t.Errorf("%s differs after the round trip %s", name, firstDiff(b, got[name]))
			break
		}
	}
}

// firstDiff names where two byte slices first differ, with the text around it.
func firstDiff(a, b []byte) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	lo := max(i-40, 0)
	return fmt.Sprintf("at byte %d: want %q got %q", i, a[lo:min(i+40, len(a))], b[lo:min(i+40, len(b))])
}

func TestFindAnswersWholeWordsAndPrefixes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "copy.db")
	if err := Copy(ctx, file, "testdata/rulebook"); err != nil {
		t.Fatal(err)
	}
	if err := BuildFind(ctx, file); err != nil {
		t.Fatal(err)
	}
	one, err := Find(ctx, file, "the")
	if err != nil || len(one) == 0 {
		t.Fatalf("find the: %v, %d ids", err, len(one))
	}
	both, err := Find(ctx, file, "the", "zzzznotaword")
	if err != nil || len(both) != 0 {
		t.Fatalf("a word nobody holds should end the answer: %v, %v", err, both)
	}
	pre, err := Find(ctx, file, "th*")
	if err != nil || len(pre) < len(one) {
		t.Fatalf("a prefix holds at least the whole word's rules: %v, %d < %d", err, len(pre), len(one))
	}
}

// A rule line names the folder and the file Write makes, so a part or a
// concern that is not a plain name is refused by the schema, before any write.
func TestARuleWhosePartOrConcernTravelsIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	i := 0
	for claim, c := range map[string][2]string{
		"a part that climbs out":       {"../escape", "ok"},
		"a concern that climbs out":    {"ok", "../../escape"},
		"a part with a slash":          {"a/b", "ok"},
		"a concern with a dot":         {"ok", "x.y"},
		"a part in upper case":         {"Upper", "ok"},
		"an empty part":                {"", "ok"},
		"a concern that starts a dash": {"ok", "-lead"},
	} {
		i++
		_, err := s.db.ExecContext(ctx, `INSERT INTO rules (id, part, concern, statement, strength, status, origin, reasoning) VALUES (?, ?, ?, 's', 'must', 'active', 'authored', '{}')`,
			fmt.Sprint("r", i), c[0], c[1])
		if err == nil {
			t.Errorf("%s: part %q concern %q went in", claim, c[0], c[1])
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO rules (id, part, concern, statement, strength, status, origin, reasoning) VALUES ('good', 'go-2', 'a-1', 's', 'must', 'active', 'authored', '{}')`); err != nil {
		t.Errorf("a plain name was refused: %v", err)
	}
	dir := t.TempDir()
	if err := s.Write(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go-2", "a-1.jsonl")); err != nil {
		t.Error(err)
	}
}

// quote makes a literal of any name that can be one, and refuses the rest, so a
// name from data is never SQL text (D30). The literal is read back by DuckDB
// itself, and what comes back is the name.
// Risk: a quote, a semicolon or a newline in a part, a concern or a path ends
// the literal early and runs the rest as a statement.
func TestQuoteKeepsAHostileNameAValueAndRefusesWhatItCannotQuote(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	ok := []string{"plain", "it's", "'; DROP TABLE rules; --", "a;b", "line\nbreak", "tab\there", "\\", "''", "\u00e9\u4e16", "--", "/*", ""}
	for _, name := range ok {
		lit, err := quote(name)
		if err != nil {
			t.Errorf("%q was refused: %v", name, err)
			continue
		}
		var got string
		if err := s.db.QueryRowContext(ctx, "SELECT "+string(lit)).Scan(&got); err != nil || got != name {
			t.Errorf("%q came back as %q, %v", name, got, err)
		}
	}
	if n, err := s.Count(ctx); err != nil || n != 0 {
		t.Errorf("the rules table holds %d rows after the names, %v", n, err)
	}
	for _, name := range []string{"a\x00b", "\x00", "bad\xffutf8", strings.Repeat("x", 3) + "\x00;"} {
		if lit, err := quote(name); err == nil {
			t.Errorf("%q was quoted as %s, not refused", name, lit)
		}
	}
}
