package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestASavedQueryIsRunByItsName: in a project, a shipped query
// runs by name through query, with their values; a name that is
// not there, and a value the query reads that was not given, end usage and
// answer no row.
// Risk: a name typed wrong answered as a SELECT, or a query run with a value
// missing that reads as no rule.
func TestASavedQueryIsRunByItsName(t *testing.T) {
	t.Parallel()
	_, run := queryProject(t)
	for _, c := range []struct {
		name string
		args []string
		code int
		want []string
		not  string
	}{
		{"find", []string{"find", "--param", "words=how"}, 0, []string{"go.a.2"}, "go.a.1"},
		{"the rules for a file", []string{"rules-for-files", "--file", "a/main.go"}, 0, []string{"go.a.1", "go.a.2", "go.a.3", "(no scope)"}, "b/lib.go"},
		{"a slip", []string{"fnd"}, 2, []string{`did you mean "find"`, "find, review-rules, review-rules-for-files, rules-for-files"}, "go.a."},
		{"no words", []string{"find"}, 2, []string{"--param words="}, "go.a."},
		{"no path", []string{"rules-for-files"}, 2, []string{"--file"}, "go.a."},
	} {
		code, said := run(".", append([]string{"query"}, c.args...)...)
		line := strings.Join(strings.Fields(said), " ")
		missing := slices.ContainsFunc(c.want, func(w string) bool { return !strings.Contains(line, w) })
		if code != c.code || missing || strings.Contains(line, c.not) {
			t.Errorf("%s: exit %d, want %d with %q and no %q\n%s", c.name, code, c.code, c.want, c.not, said)
		}
	}
}

// TestAQueryOfAProjectIsNotReadyInARulebooksFolder: a saved query that reads a
// project's tables ends not ready in the
// rulebook's own folder and says why; one of the rulebook's tables runs there.
// Risk: the engine's words about a missing table read as a broken query.
func TestAQueryOfAProjectIsNotReadyInARulebooksFolder(t *testing.T) {
	t.Parallel()
	_, run := queryProject(t)
	const why = "this folder holds a rulebook and no project"
	for _, args := range [][]string{{"find", "--param", "words=why"}, {"rules-for-files", "--file", "a/main.go"}} {
		code, said := run("book", append([]string{"query"}, args...)...)
		if line := strings.Join(strings.Fields(said), " "); code != 4 || !strings.Contains(line, why) || strings.Contains(line, "Error") {
			t.Errorf("%q: exit %d, want 4 with %q\n%s", args, code, why, said)
		}
	}
	if code, said := run("book", "query", "SELECT rule_id FROM rules"); code != 0 || !strings.Contains(said, "go.a.1") {
		t.Errorf("the rulebook's own tables: exit %d\n%s", code, said)
	}
}

// TestAQuestionByNameIsOfferedWhatASelectIs: the shipped query that reads a
// rule's standing answers by its name as the SELECT typed does.
// Risk: a question by name is offered less than the SELECT typed.
func TestAQuestionByNameIsOfferedWhatASelectIs(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"book/tools.jsonl":         `{"tool_id":"review","description":"A person reviews the change.","hand_written_presets":false}` + "\n",
		"book/example_pairs.jsonl": `{"rule_id":"go.a.2","number":1,"target":"source"}` + "\n",
		"book/bindings.jsonl":      `{"rule_id":"go.a.2","n":1,"tool_id":"review","target":"source","entry":"Is it said how?","severity":"warning","rung":6,"run_point":"review","pair":1}` + "\n",
	})
	set, _, err := coreapi.SavedQueries(testWorld(t, nil, config.Config{}).Assets, nil)
	if err != nil {
		t.Fatalf("SavedQueries: %v", err)
	}
	var sql string
	for _, q := range set {
		if q.Name == "review-rules" {
			sql = q.SQL
		}
	}
	typedCode, typed := run(".", "query", sql)
	code, said := run(".", "query", "review-rules")
	if code != 0 || code != typedCode || said != typed || !strings.Contains(said, "Is it said how?") {
		t.Errorf("by name: exit %d\n%stype it: exit %d\n%s", code, said, typedCode, typed)
	}
}
