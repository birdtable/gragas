package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestTheRulesForAFileSayWhereTheyAreExcept: a rule with exemptions by a glob
// of files keeps one row, which gives the paths and the reason of each; an
// exemption of the package's folder lifts the rule there. The grouped answer
// says each on the rule's own line, and as fields in its document.
// Risk: a rule is told as applying and the exemption written for some of its
// files is not, or a rule with two exemptions is told twice.
func TestTheRulesForAFileSayWhereTheyAreExcept(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	book := filepath.Join(dir, "book")
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	writeFiles(t, dir, map[string]string{
		"book/dimensions.jsonl": readIn(t, book, "dimensions.jsonl") + lines(`{"dimension_id":"path","description":"d","when_missing":"nothing"}`),
		"book/tags.jsonl": readIn(t, book, "tags.jsonl") + lines(`{"description":"d","dimension_id":"path","tag_id":"path.b"}`,
			`{"description":"d","dimension_id":"path","tag_id":"path.gen"}`, `{"description":"d","dimension_id":"path","tag_id":"path.test"}`),
		"book/tag_matchers.jsonl": lines(`{"tag_id":"path.b","matcher_kind":"path","pattern":"b/**"}`,
			`{"tag_id":"path.gen","matcher_kind":"path","pattern":"**/*.gen.go"}`, `{"tag_id":"path.test","matcher_kind":"path","pattern":"**/*_test.go"}`),
		"book/scopes.jsonl": readIn(t, book, "scopes.jsonl") + lines(`{"description":"d","scope_id":"b"}`,
			`{"description":"d","scope_id":"generated"}`, `{"description":"d","scope_id":"tests"}`),
		"book/scope_tags.jsonl": readIn(t, book, "scope_tags.jsonl") + lines(`{"is_excluded":false,"scope_id":"b","tag_id":"path.b"}`,
			`{"is_excluded":false,"scope_id":"generated","tag_id":"path.gen"}`, `{"is_excluded":false,"scope_id":"tests","tag_id":"path.test"}`),
		"book/exemptions.jsonl": lines(`{"rule_id":"go.a.2","scope_id":"b","reason":"The folder b is old."}`,
			`{"rule_id":"go.a.1","scope_id":"tests","reason":"A test says it by its name."}`,
			`{"rule_id":"go.a.1","scope_id":"generated","reason":"A generator wrote it."}`),
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "exemptions by path"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	code, said := run(".", "query", "rules-for-files", "--file", "a/main.go", "--file", "b/lib.go", "--json")
	var doc struct {
		Columns []string
		Rows    [][]string
	}
	if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
		t.Fatalf("query: exit %d, %v, want 0 and one document\n%s", code, err, said)
	}
	got := []string{}
	for _, r := range doc.Rows {
		if r[1] == "go.a.1" || r[1] == "go.a.2" {
			got = append(got, strings.Join([]string{r[0], r[1], r[8], r[9]}, "|"))
		}
	}
	slices.Sort(got)
	got = slices.Compact(got)
	const both = "**/*.gen.go\n**/*_test.go|A generator wrote it.\nA test says it by its name."
	if len(got) != 3 || got[0] != "a/main.go|go.a.1|"+both || got[1] != "a/main.go|go.a.2|b/**|The folder b is old." ||
		got[2] != "b/lib.go|go.a.1|"+both {
		t.Errorf("the exceptions are %q\n%s", got, said)
	}

	asked := []string{"query", "--file", "a/main.go", "--file", "b/lib.go"}
	code, said = run(".", asked...)
	flat := strings.Join(strings.Fields(said), " ")
	for _, want := range []string{
		"Say why.; except in **/*.gen.go, because A generator wrote it.; except in **/*_test.go, because A test says it by its name.",
		"Say how.; except in b/**, because The folder b is old.",
	} {
		if code != 0 || !strings.Contains(flat, want) {
			t.Errorf("the grouped answer: exit %d, want 0 and %q\n%s", code, want, said)
		}
	}
	code, said = run(".", append(asked, "--json")...)
	var grouped struct {
		Rules struct {
			Groups map[string]struct {
				Rules []struct {
					ID     string
					Except []struct{ Paths, Reason string }
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(said), &grouped); code != 0 || err != nil {
		t.Fatalf("the document: exit %d, %v\n%s", code, err, said)
	}
	excepted := []string{}
	for _, g := range grouped.Rules.Groups {
		for _, r := range g.Rules {
			for _, e := range r.Except {
				excepted = append(excepted, r.ID+"|"+e.Paths+"|"+e.Reason)
			}
		}
	}
	slices.Sort(excepted)
	want := []string{"go.a.1|**/*.gen.go|A generator wrote it.", "go.a.1|**/*_test.go|A test says it by its name.", "go.a.2|b/**|The folder b is old."}
	if !slices.Equal(slices.Compact(excepted), want) {
		t.Errorf("the document's exemptions are %q, want %q\n%s", excepted, want, said)
	}
}
