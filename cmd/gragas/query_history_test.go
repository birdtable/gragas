package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAQuerysRuleHistoryIsTheHistorysLines: rule_history has a row for each
// line of history.jsonl that is not blank, numbered by the line's place in the
// file, in the rulebook's own folder and in the project that pins it. A line
// about no rule names none, and in the rulebook's folder a line that is no
// entry has its number alone; a project takes no rulebook with such a line.
// Risk: a row is numbered by the entry's own number, which two lines may
// share after a merge, or a line is left out of the count.
func TestAQuerysRuleHistoryIsTheHistorysLines(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	first := strings.TrimSpace(readIn(t, dir, "book/history.jsonl"))
	// A digest of no line: a load reads each line by itself, and check holds
	// the chain.
	digest := "sha256:" + strings.Repeat("a", 64)
	rule := func(at, extra string) string {
		return fmt.Sprintf(`{"format":%d,"number":2,"kind":"promote","entity":"rule:go.a.1","before":{"status":"trial"},"after":{"status":"active"},`, model.FormatVersion) +
			`"previous":"` + digest + `","who":"a b","when":"` + at + `","plan":"` + digest + `"` + extra + `}`
	}
	// Two lines share number 2, and a blank line stands between.
	one, two := rule("2026-01-03T00:00:00Z", `,"decision":"why"`), rule("2026-01-02T00:00:00Z", "")
	for _, c := range []struct {
		folder, between string
		want            []string
	}{
		{".", "", []string{"<nil> 1 init <nil> <nil>", "go.a.1 2 promote why active", "go.a.1 4 promote <nil> active"}},
		{"book", "not an entry\n", []string{"<nil> 1 init <nil> <nil>", "go.a.1 2 promote why active", "<nil> 4 <nil> <nil> <nil>", "go.a.1 5 promote <nil> active"}},
	} {
		writeFiles(t, dir, map[string]string{"book/history.jsonl": first + "\n" + one + "\n\n" + c.between + two + "\n"})
		code, said := run(c.folder, "query", "SELECT rule_id, number, kind, decision, status_after FROM rule_history ORDER BY number", "--json")
		var doc struct{ Rows [][]any }
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("in %s: exit %d, %v\n%s", c.folder, code, err, said)
		}
		var got []string
		for _, r := range doc.Rows {
			got = append(got, strings.TrimSpace(fmt.Sprintln(r...)))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("in %s: %q, want %q", c.folder, got, c.want)
		}
	}
}
