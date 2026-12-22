package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// exemptByPathProject is queryProject with three rules of no scope that are each
// exempt by path: go.a.4 by the folder b and all below it, go.a.5 by generated
// files, of which b holds one, and go.a.6 by the three globs of test files, of
// which a holds one. go.a.3, which is judged per package, is exempt by those
// three too. Each has a binding, so that check judges it.
func exemptByPathProject(t *testing.T) func(folder string, args ...string) (int, string) {
	t.Helper()
	dir, run := queryProject(t)
	book := filepath.Join(dir, "book")
	lines := func(rows ...string) string { return strings.Join(rows, "\n") + "\n" }
	rules, sources, bindings := readIn(t, book, "rules.jsonl"), readIn(t, book, "rule_sources.jsonl"), ""
	for _, id := range []string{"go.a.3", "go.a.4", "go.a.5", "go.a.6"} {
		bindings += `{"rule_id":"` + id + `","n":1,"tool_id":"golangci-lint","target":"source","entry":"` + id + `","severity":"error","rung":0,"run_point":"commit"}` + "\n"
		if id == "go.a.3" {
			continue
		}
		rules += `{"rule_id":"` + id + `","statement":"Say it.","strength":"must","status":"active","origin":"authored"}` + "\n"
		sources += `{"rule_id":"` + id + `","source_id":"s1","backs":"statement","n":1}` + "\n"
	}
	writeFiles(t, dir, map[string]string{
		"book/rules.jsonl": rules, "book/rule_sources.jsonl": sources, "book/bindings.jsonl": bindings,
		"book/tools.jsonl": lines(`{"tool_id":"golangci-lint","description":"d","hand_written_presets":false}`),
		"book/tags.jsonl": readIn(t, book, "tags.jsonl") +
			lines(`{"description":"d","dimension_id":"path","tag_id":"path.b"}`, `{"description":"d","dimension_id":"path","tag_id":"path.generated"}`,
				`{"description":"d","dimension_id":"path","tag_id":"path.test-go"}`, `{"description":"d","dimension_id":"path","tag_id":"path.test"}`, `{"description":"d","dimension_id":"path","tag_id":"path.spec"}`),
		"book/dimensions.jsonl": readIn(t, book, "dimensions.jsonl") + lines(`{"dimension_id":"path","description":"d","when_missing":"nothing"}`),
		"book/tag_matchers.jsonl": lines(`{"tag_id":"path.b","matcher_kind":"path","pattern":"b/**"}`,
			`{"tag_id":"path.generated","matcher_kind":"path","pattern":"**/*.gen.go"}`,
			`{"tag_id":"path.test-go","matcher_kind":"path","pattern":"**/*_test.go"}`, `{"tag_id":"path.test","matcher_kind":"path","pattern":"**/*.test.*"}`,
			`{"tag_id":"path.spec","matcher_kind":"path","pattern":"**/*.spec.*"}`),
		"book/scopes.jsonl": readIn(t, book, "scopes.jsonl") + lines(`{"description":"d","scope_id":"b"}`, `{"description":"d","scope_id":"generated"}`, `{"description":"d","scope_id":"tests"}`),
		"book/scope_tags.jsonl": readIn(t, book, "scope_tags.jsonl") + lines(`{"is_excluded":false,"scope_id":"b","tag_id":"path.b"}`,
			`{"is_excluded":false,"scope_id":"generated","tag_id":"path.generated"}`,
			`{"is_excluded":false,"scope_id":"tests","tag_id":"path.test-go"}`, `{"is_excluded":false,"scope_id":"tests","tag_id":"path.test"}`,
			`{"is_excluded":false,"scope_id":"tests","tag_id":"path.spec"}`),
		"book/exemptions.jsonl": lines(`{"rule_id":"go.a.4","scope_id":"b","reason":"The folder b is old."}`,
			`{"rule_id":"go.a.5","scope_id":"generated","reason":"A generator wrote it."}`,
			`{"rule_id":"go.a.6","scope_id":"tests","reason":"A test says it by its name."}`, `{"rule_id":"go.a.3","scope_id":"tests","reason":"A test is no command."}`),
		"b/lib.gen.go":   "package b\n",
		"a/main_test.go": "package main\n",
	})
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "a rulebook with exemptions by path"}} {
		configtest.MustGit(t, dir, nil, args...)
	}
	return run
}

// askedRows are the rows of the query, each as its cells in one line.
func askedRows(t *testing.T, run func(string, ...string) (int, string), args ...string) []string {
	t.Helper()
	code, said := run(".", append([]string{"query", "--json"}, args...)...)
	var doc struct{ Rows [][]any }
	if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil {
		t.Fatalf("query: exit %d, %v, want 0 and one document\n%s", code, err, said)
	}
	out := []string{}
	for _, r := range doc.Rows {
		out = append(out, strings.TrimSpace(fmt.Sprintln(r...)))
	}
	return out
}

// TestAnExemptionByPathLiftsInAQueryWhatItLiftsInCheck: a rule exempt in a
// package's folder is told of no file there, and check says it is exempt there;
// a rule exempt by a glob of files is told of every file, the one it matches
// too, and check judges it. The views follow check, which matches a glob
// against the package's folder, so an exemption by a glob of files lifts
// nothing in either.
// Risk: a query leaves out a rule that check then reports, or tells an agent of
// one that check has lifted.
func TestAnExemptionByPathLiftsInAQueryWhatItLiftsInCheck(t *testing.T) {
	t.Parallel()
	run := exemptByPathProject(t)
	for _, c := range []struct {
		name, rule string
		files      []string
		want       []string
	}{
		{"by the package's folder", "go.a.4", []string{"a/main.go", "b/lib.go", "b/lib.gen.go"}, []string{"a/main.go"}},
		{"by a glob of files", "go.a.5", []string{"a/main.go", "b/lib.go", "b/lib.gen.go"}, []string{"a/main.go", "b/lib.gen.go", "b/lib.go"}},
		{"by three globs of files", "go.a.6", []string{"a/main_test.go", "a/main.go"}, []string{"a/main.go", "a/main_test.go"}},
	} {
		args := []string{"SELECT path FROM file_rules WHERE list_contains($files, path) AND rule_id = $rule ORDER BY 1", "--param", "rule=" + c.rule}
		for _, f := range c.files {
			args = append(args, "--file", f)
		}
		if got := askedRows(t, run, args...); !slices.Equal(got, c.want) {
			t.Errorf("%s: %s is told of %q, want %q", c.name, c.rule, got, c.want)
		}
	}
	_, said := run(".", "check", "--json")
	var doc struct{ Exempt []string }
	if err := json.Unmarshal([]byte(said), &doc); err != nil {
		t.Fatalf("check: %v\n%s", err, said)
	}
	if want := []string{"go.a.4: exempt in b (path b/**): The folder b is old."}; !slices.Equal(doc.Exempt, want) {
		t.Errorf("check says exempt of %q, want %q", doc.Exempt, want)
	}
}

// TestAQueryCanSayWhichExemptionByPathLiftedNoRule: for the rules a query tells
// of a file, the same query can give the paths and the reason of an exemption
// that lifted none of them there, so that an answer can say "except in <paths>,
// because <reason>".
// Risk: a rule is told as applying, and the exemption its rulebook wrote for
// some of the files is nowhere to be seen.
func TestAQueryCanSayWhichExemptionByPathLiftedNoRule(t *testing.T) {
	t.Parallel()
	const beside = `WITH held AS (SELECT path, rule_id FROM file_rules UNION SELECT f.path, p.rule_id FROM package_rules p JOIN files f USING (package_id))
SELECT h.path, h.rule_id, string_agg(m.pattern, ', ' ORDER BY m.pattern) AS except_in, e.reason
FROM held h JOIN exemptions e USING (rule_id) JOIN scope_tags s ON s.scope_id = e.scope_id AND NOT s.is_excluded JOIN tag_matchers m ON m.tag_id = s.tag_id AND m.matcher_kind = 'path'
WHERE list_contains($files, h.path) GROUP BY h.path, h.rule_id, e.scope_id, e.reason ORDER BY 1, 2`
	got := askedRows(t, exemptByPathProject(t), beside, "--file", "a/main.go", "--file", "b/lib.go")
	want := []string{
		"a/main.go go.a.3 **/*.spec.*, **/*.test.*, **/*_test.go A test is no command.",
		"a/main.go go.a.4 b/** The folder b is old.",
		"a/main.go go.a.5 **/*.gen.go A generator wrote it.",
		"a/main.go go.a.6 **/*.spec.*, **/*.test.*, **/*_test.go A test says it by its name.",
		"b/lib.go go.a.5 **/*.gen.go A generator wrote it.",
		"b/lib.go go.a.6 **/*.spec.*, **/*.test.*, **/*_test.go A test says it by its name.",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the exemptions beside the rules are %q, want %q", got, want)
	}
}
