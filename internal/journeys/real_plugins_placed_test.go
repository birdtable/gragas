package journeys

import (
	"path/filepath"
	"strings"
	"testing"
)

// The projects of a repository's folder with the real plugins. This case sets each one up with init and prints what
// init and check say of it into the job log. It shows nothing yet of what they must say: the lines init prints are
// followed, and each break planted, once a run has shown their form.

// placedBook is a small book that binds one must rule to each of four linters.
func placedBook() map[string]string {
	rule := func(n, files, tool, entry, more string) string {
		return `{"id":"go.errors.` + n + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"files":["` + files + `"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"bindings":[{"tool":"` + tool + `","target":"source","entry":"` + entry + `","severity":"error","rung":0,"run_point":"push"` + more + `}]}` + "\n"
	}
	tool := func(name string) string {
		return `{"description":"` + name + `","hand_written_presets":false,"parts":[],"tool_id":"` + name + `"}` + "\n"
	}
	return map[string]string{
		"rulebook/rulebook.json": `{"contract":3,"name":"example","version":"1.0.0","kind":"base","language":"en","min_engine":"0.1.0",` +
			`"licence_rules":"CC-BY-4.0","licence_presets":"CC-BY-4.0","contribution":"open","decision_required":false,"trial_releases":1,` +
			`"review_days":30,"statement_words":0,"reasoning_words":0,"checker_second_reviewer":true,"checker_proof":"sandboxed",` +
			`"presets_in_tree":false,"rule_file_dimensions":["layer","part","concern"],"owners":[{"checker_publishers":false,"owner_id":"team-a"}],` +
			`"layers":[{"key":"lang","name":"Language","parts":[{"key":"go","name":"Go","concerns":[{"key":"errors","name":"Errors"}]}]}]}` + "\n",
		"rulebook/dimensions.jsonl": `{"description":"Layer","dimension_id":"layer","when_missing":"nothing"}
{"description":"Part","dimension_id":"part","when_missing":"nothing"}
{"description":"Concern","dimension_id":"concern","when_missing":"nothing"}
`,
		"rulebook/tag_relations.jsonl": `{"related_tag_id":"lang","relation":"implies","tag_id":"go"}
{"related_tag_id":"go","relation":"implies","tag_id":"go.errors"}
`,
		"rulebook/tags.jsonl": `{"description":"Language","dimension_id":"layer","position":1,"tag_id":"lang"}
{"description":"Go","dimension_id":"part","position":1,"tag_id":"go"}
{"description":"Errors","dimension_id":"concern","position":1,"tag_id":"go.errors"}
`,
		"rulebook/sources.jsonl": `{"kind":"guide","locator":"url:https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go","verified":"2026-11-01"}` + "\n",
		"rulebook/tools.jsonl":   tool("ast-grep") + tool("golangci-lint") + tool("markdownlint-cli2") + tool("tsc"),
		"rulebook/lang/go/rules/errors.jsonl": rule("1", "**/*.go", "golangci-lint", "errcheck", "") +
			rule("2", "**/*.ts", "tsc", "strict", "") +
			rule("3", "**/*.ts", "ast-grep", "no-console", `,"value":{"language":"typescript","rule":{"pattern":"console.log($A)"}}`) +
			rule("4", "**/*.md", "markdownlint-cli2", "MD040", ""),
	}
}

// TestRealPluginsInAFolderSayWhatTheyPrint: a release of the small book, and each project of each repository set up
// from its own folder.
// Risk: the real plugins refuse a project in a folder, which the stand-ins never do.
func TestRealPluginsInAFolderSayWhatTheyPrint(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	source := builtSourceOf(t, env, placedBook())
	for _, name := range []string{"ast-grep", "golangci-lint", "markdownlint-cli2", "tsc"} {
		realApproved(t, source, plugins, name)
	}
	ends(t, "preset in the book", run(t, source.book, env, "preset", "--apply"), 0, "done")
	commitAll(t, source.book, env)
	built := source.release(t, "")

	for _, s := range scenes {
		name := s.name
		dir := newFolder(t)
		put(t, dir, s.files)
		gitIn(t, dir, env, "init", "-q", "-b", "main")
		commitAll(t, dir, env)
		for _, p := range s.projects {
			at := filepath.Join(dir, p)
			args := []string{"init", "--kind", "project", "--rulebook", built.name, "--from", source.bare,
				"--version", built.version, "--tags", "part:go"}
			for _, line := range [][]string{append(args, "--json"), append(args, "--apply"), {"fetch", "--apply"}, {"check"}, {"check", "--json"}} {
				r := run(t, at, env, line...)
				t.Logf("%s, %s: gragas %s ended %d\n%s%s", name, p, strings.Join(line, " "), r.code, r.stdout, r.stderr)
				if len(line) > 1 && line[len(line)-1] == "--apply" && line[0] == "init" && r.code != 0 {
					t.Errorf("%s, %s: init --apply ended %d", name, p, r.code)
				}
			}
		}
	}
}
