package store

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Load("testdata/rulebook"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Count(); n != 1141 {
		t.Fatalf("%d rules read, want 1141", n)
	}
	out := t.TempDir()
	if err := s.Write(out); err != nil {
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
	file := filepath.Join(t.TempDir(), "copy.db")
	if err := Copy(file, "testdata/rulebook"); err != nil {
		t.Fatal(err)
	}
	if err := BuildFind(file); err != nil {
		t.Fatal(err)
	}
	one, err := Find(file, "the")
	if err != nil || len(one) == 0 {
		t.Fatalf("find the: %v, %d ids", err, len(one))
	}
	both, err := Find(file, "the", "zzzznotaword")
	if err != nil || len(both) != 0 {
		t.Fatalf("a word nobody holds should end the answer: %v, %v", err, both)
	}
	pre, err := Find(file, "th*")
	if err != nil || len(pre) < len(one) {
		t.Fatalf("a prefix holds at least the whole word's rules: %v, %d < %d", err, len(pre), len(one))
	}
}

// A rule line names the folder and the file Write makes, so a part or a
// concern that is not a plain name is refused by the schema, before any write.
func TestARuleWhosePartOrConcernTravelsIsRefused(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, c := range [][2]string{{"../escape", "ok"}, {"ok", "../../escape"}, {"a/b", "ok"}, {"ok", "x.y"}, {"Upper", "ok"}, {"", "ok"}, {"ok", "-lead"}} {
		_, err := s.db.Exec(`INSERT INTO rules (id, part, concern, statement, strength, status, origin, reasoning) VALUES (?, ?, ?, 's', 'must', 'active', 'authored', '{}')`,
			fmt.Sprint("r", i), c[0], c[1])
		if err == nil {
			t.Errorf("part %q concern %q went in", c[0], c[1])
		}
	}
	if _, err := s.db.Exec(`INSERT INTO rules (id, part, concern, statement, strength, status, origin, reasoning) VALUES ('good', 'go-2', 'a-1', 's', 'must', 'active', 'authored', '{}')`); err != nil {
		t.Errorf("a plain name was refused: %v", err)
	}
	dir := t.TempDir()
	if err := s.Write(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go-2", "a-1.jsonl")); err != nil {
		t.Error(err)
	}
}
