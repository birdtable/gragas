package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// rulesDoc is what a test reads of the document of the rules for some files.
type rulesDoc struct {
	Word  string
	Rules struct {
		Groups map[string]struct {
			Rules []struct{ ID string }
		}
		NotUnderstood []string `json:"not_understood"`
		NotShown      int      `json:"proposed_not_shown"`
	}
}

// ids is each group of the document with its rules.
func (d rulesDoc) ids() []string {
	out := []string{}
	for _, name := range slices.Sorted(maps.Keys(d.Rules.Groups)) {
		var ids []string
		for _, r := range d.Rules.Groups[name].Rules {
			ids = append(ids, r.ID)
		}
		out = append(out, name+" "+strings.Join(ids, ","))
	}
	return out
}

// TestAQueryOfFilesAloneAnswersTheirRules: with files and no SELECT, a
// project's query gives the rules in force for them under each scope that
// held, a rule with no scope among them. A proposed rule is counted and not
// shown, and --all shows it, in a group marked proposed. An answer over the
// guard says the next command, a path outside the project is refused, and
// each flag of the other form is usage.
// Risk: a rule that applies to a file is left out, or a proposed one is read
// as in force.
func TestAQueryOfFilesAloneAnswersTheirRules(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	rules := filepath.Join(dir, "book", "rules.jsonl")
	held, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"book/rules.jsonl": string(held) + `{"rule_id":"go.a.4","statement":"Say where.","strength":"may","status":"proposed","origin":"authored"}` + "\n",
	})
	before := projectPaths(t, dir)

	read := func(args ...string) rulesDoc {
		t.Helper()
		code, said := run(".", append(append([]string{"query"}, args...), "--json")...)
		var doc rulesDoc
		if err := json.Unmarshal([]byte(said), &doc); code != 0 || err != nil || doc.Word != "done" {
			t.Fatalf("query %q: exit %d, %v\n%s", args, code, err, said)
		}
		return doc
	}
	got := read("--file", "a/main.go", "--file", "c/serve.go", "--file", "a/none.go")
	want := []string{"(no scope) go.a.2", "command go.a.3", "command-or-library go.a.1"}
	if !slices.Equal(got.ids(), want) || got.Rules.NotShown != 1 || len(got.Rules.NotUnderstood) != 0 {
		t.Errorf("in force: %q, %d not shown, not understood %q; want %q, 1 and none: a file not there yet is judged by its path", got.ids(), got.Rules.NotShown, got.Rules.NotUnderstood, want)
	}
	all := read("--file", "a/main.go", "--all")
	want = []string{"(no scope) go.a.2", "command go.a.3", "command-or-library go.a.1", "proposed:(no scope) go.a.4"}
	if !slices.Equal(all.ids(), want) || all.Rules.NotShown != 0 {
		t.Errorf("all: %q, %d not shown; want %q and 0", all.ids(), all.Rules.NotShown, want)
	}

	for _, c := range []struct {
		folder string
		args   []string
		code   int
		want   []string
	}{
		{".", []string{"--file", "a/main.go"}, 0, []string{"go.a.1", "Say why.", "1 proposed rule not shown", "--all"}},
		{".", []string{"--file", "a/main.go", "--size-guard", "1"}, 0, []string{"rows 1 to 1 of 3", "--offset 1", "--file a/main.go"}},
		{".", []string{"--file", "a/main.go", "--offset", "4"}, 2, []string{"past the answer"}},
		{".", []string{"--file", "../elsewhere.go"}, 5, []string{"leaves the repository"}},
		{".", []string{"SELECT 1", "--all"}, 2, []string{"--all goes with no SELECT"}},
		{".", []string{"--file", "a/main.go", "--param", "s=any"}, 2, []string{"--param"}},
		{".", []string{"--all"}, 2, []string{"--files-from"}},
		{"book", []string{"--file", "rules.jsonl"}, 5, []string{"asked in a project"}},
	} {
		code, said := run(c.folder, append([]string{"query"}, c.args...)...)
		said = strings.Join(strings.Fields(said), " ")
		for _, want := range c.want {
			if code != c.code || !strings.Contains(said, want) {
				t.Errorf("%s %q: exit %d, want %d and %q\n%s", c.folder, c.args, code, c.code, want, said)
			}
		}
	}
	if after := projectPaths(t, dir); !slices.Equal(after, before) {
		t.Errorf("the project's files after the queries = %q, want %q", after, before)
	}
}
