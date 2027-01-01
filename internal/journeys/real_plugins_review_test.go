package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reviewOfFiles adds to the book the real claude-review plugin, approved, and two rules a review holds, one for Go
// files and one for TypeScript files, each a copy of the fixture's own review rule with its example pair.
func reviewOfFiles(plugins string) func(*testing.T, builtSource) {
	return func(t *testing.T, s builtSource) {
		t.Helper()
		bundle, version := realBundle(t, plugins, "claude-review")
		folder := filepath.Join("vendor", "claude-review", version)
		put(t, filepath.Join(s.book, folder), map[string]string{
			"plugin.json": read(t, bundle, "plugin.json"),
			"plugin.wasm": read(t, bundle, "plugin.wasm"),
		})
		ends(t, "plugin add claude-review", run(t, s.book, s.env, "plugin", "add", filepath.ToSlash(folder), "--apply"), 0, "done")
		ref := "claude-review@" + version
		shown := run(t, s.book, s.env, "plugin", "approve", ref)
		digest := recordDigest.FindString(shown.stdout + shown.stderr)
		if digest == "" {
			t.Fatalf("plugin approve %s shows no digest\n%s%s", ref, shown.stdout, shown.stderr)
		}
		ends(t, "plugin approve claude-review", run(t, s.book, s.env, "plugin", "approve", ref, "--digest", digest, "--apply"), 0, "done")

		const file = "core/base/rules/targets.jsonl"
		rows := read(t, s.book, file)
		for _, r := range [][3]string{
			{"base.targets.90", "**/*.go", "Name a Go file for what it holds."},
			{"base.targets.91", "**/*.ts", "Name a TypeScript file for what it holds."},
		} {
			id, files, statement := r[0], r[1], r[2]
			rows += `{"id":"` + id + `","statement":"` + statement + `","strength":"must","status":"active","review_by":"2027-03-01",` +
				`"origin":"authored","files":["` + files + `"],"tags":["base","base.targets","core","owner.alex"],` +
				`"sources":[{"ref":"house-call","backs":"statement"}],"pairs":[{"number":1,"target":"prose"}],` +
				`"bindings":[{"tool":"review","target":"prose","entry":"` + id + `-reviewed","value":"a person looks","severity":"warning",` +
				`"rung":6,"run_point":"review","pair":1,"pair_path":"README.md"}]}` + "\n"
			pair := map[string]string{}
			for _, half := range []string{"good.md", "bad.md"} {
				pair[half] = read(t, s.book, "pairs/go.layout.1/1/"+half)
			}
			put(t, filepath.Join(s.book, "pairs", id, "1"), pair)
		}
		write(t, s.book, file, rows)
	}
}

// TestRealPluginsAReviewListsTheRulesOfTheFiles: a project on a release that ships the real claude-review plugin gets
// no review file until it opts in. Opted in, a change to a Go file is asked the rules a review holds for Go files and
// not the one for TypeScript files, which the list of the whole project does hold.
// Risk: a reader of a Go change is handed another language's rules, or a project that asked for nothing is written a
// file its reviewer takes in.
func TestRealPluginsAReviewListsTheRulesOfTheFiles(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	env, _, _, dir := onBuiltRelease(t, reviewOfFiles(plugins))
	review := filepath.Join(dir, ".claude", "skills", "gragas-review", "SKILL.md")
	if _, err := os.Lstat(review); !os.IsNotExist(err) {
		t.Fatalf("a project that did not opt in has a review file: %v", err)
	}
	asPlanned(t, dir, env, "init --agents", "init", "--agents", "claude-review")
	t.Logf("the review file:\n%s", read(t, dir, filepath.Join(".claude", "skills", "gragas-review", "SKILL.md")))

	write(t, dir, "main.go", "package main\n")
	write(t, dir, "answer.ts", "export const answer = 42\n")
	asked := func(args ...string) string {
		t.Helper()
		got := run(t, dir, env, append([]string{"query"}, args...)...)
		ends(t, "query "+strings.Join(args, " "), got, 0, "base.")
		t.Logf("query %s:\n%s", strings.Join(args, " "), got.stdout)
		return got.stdout
	}
	all := asked("review-rules")
	goFile := asked("review-rules-for-files", "--file", "main.go")
	tsFile := asked("review-rules-for-files", "--file", "answer.ts")
	for _, c := range []struct {
		where, list, id string
		want            bool
	}{
		{"the whole project", all, "base.targets.90", true},
		{"the whole project", all, "base.targets.91", true},
		{"main.go", goFile, "base.targets.90", true},
		{"main.go", goFile, "base.targets.91", false},
		{"answer.ts", tsFile, "base.targets.91", true},
		{"answer.ts", tsFile, "base.targets.90", false},
	} {
		if strings.Contains(c.list, c.id) != c.want {
			t.Errorf("%s: %s listed = %t, want %t:\n%s", c.where, c.id, !c.want, c.want, c.list)
		}
	}
}
