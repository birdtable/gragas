package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// TestAHooksPrintedAnswerIsHeldToTheSizeGuard: with --hook the guard counts
// what is printed, the notes, the headings, the group lines and the document's
// escapes among it, and a cut answer ends in the line that counts the rest.
// Risk: a harness holds the text to a length, and puts a preview in the place
// of an answer that was said to fit.
func TestAHooksPrintedAnswerIsHeldToTheSizeGuard(t *testing.T) {
	t.Parallel()
	dir, cfg, _ := queryProjectOver(t)
	// rules enough that the groups are cut too
	more := map[string]string{}
	for _, f := range []struct{ path, row string }{
		{"book/rules.jsonl", `{"rule_id":"go.a.%","statement":"Say <which> & \"why\" of the case numbered %.","strength":"must","status":"active","origin":"authored"}`},
		{"book/rule_sources.jsonl", `{"rule_id":"go.a.%","source_id":"s1","backs":"statement","n":1}`},
	} {
		had, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.path)))
		if err != nil {
			t.Fatal(err)
		}
		more[f.path] = string(had)
		for i := range 30 {
			more[f.path] += strings.ReplaceAll(f.row, "%", strconv.Itoa(i+10)) + "\n"
		}
	}
	writeFiles(t, dir, more)
	// characters a JSON string escapes, in many rows
	const rows = `SELECT '<a & "b" \ c>' || range::VARCHAR AS word FROM range(60) ORDER BY range`
	// paths with no file yet are named in a long note in front of the answer
	var missing []string
	for i := range 4 {
		missing = append(missing, "--file", "a/a-file-that-is-not-there-yet-number-"+strconv.Itoa(i)+".go")
	}
	grouped := []string{"query", "--file", "a/main.go", "--file", "c/serve.go"}
	for name, c := range map[string]struct {
		args  []string
		guard int
		doc   bool
	}{
		"rows":                 {append([]string{"query", rows}, missing...), 200, false},
		"rows in a document":   {append([]string{"query", rows, "--answer-at", "a.b"}, missing...), 200, true},
		"groups":               {append(grouped, missing...), 320, false},
		"groups in a document": {append(append(grouped, "--answer-at", "a.b"), missing...), 320, true},
	} {
		// an answer at the edge of its guard, where a line not counted shows
		sized := func(guard int) (int, string) {
			t.Helper()
			store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
			return ranReading(t.Context(), t, cfg, dir, runStores{plain: store, in: bytes.NewReader(nil)},
				append(slices.Clone(c.args), "--hook", "--size-guard", strconv.Itoa(guard))...)
		}
		_, whole := sized(100000)
		for guard := tokens(whole) + 2; guard > tokens(whole)-3; guard-- {
			if _, at := sized(guard); tokens(at) > guard {
				t.Errorf("%s: %d tokens printed over a guard of %d\n%s", name, tokens(at), guard, at)
			}
		}
		args := append(slices.Clone(c.args), "--hook", "--size-guard", strconv.Itoa(c.guard))
		store := hoststore.New(storeFiles(), nil, coreapi.StoreFill()...)
		code, said := ranReading(t.Context(), t, cfg, dir, runStores{plain: store, in: bytes.NewReader(nil)}, args...)
		if n := tokens(said); code != 0 || n > c.guard {
			t.Errorf("%s: exit %d, and %d tokens printed over a guard of %d\n%s", name, code, n, c.guard, said)
		}
		text := said
		if c.doc {
			var d struct {
				A struct{ B string } `json:"a"`
			}
			if err := json.Unmarshal([]byte(said), &d); err != nil {
				t.Errorf("%s: %v\n%s", name, err, said)
				continue
			}
			text = d.A.B
		}
		lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
		last := lines[len(lines)-1]
		if !strings.Contains(last, " left out; next: gragas query ") || !strings.Contains(last, "--offset ") {
			t.Errorf("%s: the last line is %q, want the count of the rest and its command\n%s", name, last, said)
		}
	}
}

// tokens is said at four characters to a token, as the guard counts.
func tokens(said string) int { return (utf8.RuneCountInString(said) + 3) / 4 }
