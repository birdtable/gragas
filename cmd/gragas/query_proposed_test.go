package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestARuleIsInForceOrProposedOrNeither: over a book with a rule in each
// status, the views give an active and a trial rule among those in force, a
// proposed one among the proposed alone and a retired one in neither. The
// rules for a file asked by name hold no proposed rule without all, and with
// it each says its status and where it is excepted.
// Risk: a rule that is only proposed, or one retired, is judged or told as in
// force.
func TestARuleIsInForceOrProposedOrNeither(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	book := filepath.Join(dir, "book")
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	rule := func(id, status string) string {
		return `{"rule_id":"` + id + `","statement":"Say it.","strength":"may","status":"` + status + `","origin":"authored"}`
	}
	writeFiles(t, dir, map[string]string{
		"book/rules.jsonl":        readIn(t, book, "rules.jsonl") + lines(rule("go.a.4", "proposed"), rule("go.a.5", "trial"), rule("go.a.6", "retired")),
		"book/dimensions.jsonl":   readIn(t, book, "dimensions.jsonl") + lines(`{"dimension_id":"path","description":"d","when_missing":"nothing"}`),
		"book/tags.jsonl":         readIn(t, book, "tags.jsonl") + lines(`{"description":"d","dimension_id":"path","tag_id":"path.b"}`),
		"book/tag_matchers.jsonl": lines(`{"tag_id":"path.b","matcher_kind":"path","pattern":"b/**"}`),
		"book/scopes.jsonl":       readIn(t, book, "scopes.jsonl") + lines(`{"description":"d","scope_id":"b"}`),
		"book/scope_tags.jsonl":   readIn(t, book, "scope_tags.jsonl") + lines(`{"is_excluded":false,"scope_id":"b","tag_id":"path.b"}`),
		"book/exemptions.jsonl":   lines(`{"rule_id":"go.a.4","scope_id":"b","reason":"The folder b is old."}`),
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a rule in each status"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	rows := func(args ...string) [][]string {
		t.Helper()
		code, said := run(".", append(append([]string{"query"}, args...), "--json")...)
		var doc struct{ Rows [][]string }
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
			t.Fatalf("query %q: exit %d, %v\n%s", args, code, err, said)
		}
		return doc.Rows
	}
	held := func(prefix string, want ...string) {
		t.Helper()
		got := []string{}
		for _, r := range rows(strings.ReplaceAll("SELECT rule_id FROM PREFIXfile_rules UNION SELECT rule_id FROM PREFIXpackage_rules ORDER BY 1", "PREFIX", prefix)) {
			got = append(got, r[0])
		}
		if !slices.Equal(got, want) {
			t.Errorf("the %sviews hold %q, want %q", prefix, got, want)
		}
	}
	held("", "go.a.1", "go.a.2", "go.a.3", "go.a.5")
	held("proposed_", "go.a.4")

	byName := []string{"rules-for-files", "--file", "a/main.go"}
	for _, r := range rows(byName...) {
		if r[1] == "go.a.4" || r[1] == "go.a.6" || r[7] != "" {
			t.Errorf("without all: the row %q", r)
		}
	}
	found := false
	for _, r := range rows(append(byName, "--param", "all=true")...) {
		if r[1] == "go.a.6" || (r[7] == "proposed") != (r[1] == "go.a.4") {
			t.Errorf("with all: the row %q", r)
		}
		found = found || r[1] == "go.a.4" && r[8] == "b/**" && r[9] == "The folder b is old."
	}
	if !found {
		t.Error("with all: the proposed rule does not say where it is excepted")
	}
	code, said := run(".", "query", "--file", "a/main.go", "--all")
	const want = "go.a.4 Say it.; except in b/**, because The folder b is old."
	if code != 0 || !strings.Contains(strings.Join(strings.Fields(said), " "), want) {
		t.Errorf("--all: exit %d, want 0 and %q\n%s", code, want, said)
	}
}
