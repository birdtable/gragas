package journeys

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// ruleFiles are the rule files that hold lines, each a rule as its file holds
// it, by their paths from the rulebook's folder:
// <layer>/<part>/rules/<concern>.jsonl, the part and the concern those of the
// rule's id.
func ruleFiles(t *testing.T, layer string, lines ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, line := range lines {
		var row struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		steps := strings.Split(row.ID, ".")
		if len(steps) != 3 {
			t.Fatalf("the id %q is not <part>.<concern>.<n>: %s", row.ID, line)
		}
		out[path.Join(layer, steps[0], "rules", steps[1]+".jsonl")] += line + "\n"
	}
	return out
}

// editRule sets keys in the line of the rule id, in whichever rule file of the
// rulebook folder book holds it. A rule no file holds fails the test, so an
// edit never changes nothing without a word.
func editRule(t *testing.T, book, id string, keys map[string]any) {
	t.Helper()
	edited := 0
	err := filepath.WalkDir(book, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Base(filepath.Dir(p)) != "rules" || filepath.Ext(p) != ".jsonl" {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		lines := strings.SplitAfter(string(data), "\n")
		for i, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var row map[string]any
			if err := json.Unmarshal([]byte(line), &row); err != nil {
				return err
			}
			if row["id"] != id {
				continue
			}
			maps.Copy(row, keys)
			next, err := json.Marshal(row)
			if err != nil {
				return err
			}
			lines[i] = string(next) + "\n"
			edited++
		}
		return os.WriteFile(p, []byte(strings.Join(lines, "")), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited != 1 {
		t.Fatalf("%d lines of the rulebook's rule files are the rule %s, want one", edited, id)
	}
}
