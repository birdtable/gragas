package journeys

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// twoTargets binds one key of sqlfluff, a tool the book lists as
// hand-written, at a second target.
func twoTargets(t *testing.T, s builtSource) {
	t.Helper()
	const (
		targets = "core/base/rules/targets.jsonl"
		first   = `{"tool":"sqlfluff","target":"migration"`
	)
	write(t, s.book, targets, replaced(t, read(t, s.book, targets), first,
		`{"tool":"sqlfluff","target":"workflow","entry":"one-change","value":2,"severity":"warning","rung":3,"run_point":"commit"},`+first, 1))
	commitAll(t, s.book, s.env)
}

// bookFiles are the files of the book folder dir, without its repository.
func bookFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	book := os.DirFS(dir)
	err := fs.WalkDir(book, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		data, err := fs.ReadFile(book, name)
		out[name] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// readPrefix is what a release's listing adds before why a config is not read.
var readPrefix = regexp.MustCompile(`read the config of [a-z-]+: `)

// wayToPlugin is what follows where no plugin reads a config: a release's comes
// with a later release, and a rulebook folder's is added in that folder.
var wayToPlugin = regexp.MustCompile(`(no plugin is installed for [a-z-]+, so its config cannot be read); [^"]*`)

// judged is what r's JSON says, without what a release and a folder of the
// same book say differently on purpose or in words alone: the release's
// number, the words before why a config was not read and the way to the plugin
// that would read it, the empty reasoning a release's rule without one has, and
// the finding on an installed build.
func judged(t *testing.T, r result, version string, members []string) map[string]any {
	t.Helper()
	text := wayToPlugin.ReplaceAllString(readPrefix.ReplaceAllString(r.stdout, ""), "$1")
	text = strings.ReplaceAll(text, `"release": "`+version+`"`, `"release": ""`)
	text = regexp.MustCompile(`"reasoning": \{\},?`).ReplaceAllString(text, "")
	text = regexp.MustCompile(`,(\s*[}\]])`).ReplaceAllString(text, "$1")
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("exit %d, no JSON: %v\n%s%s", r.code, err, r.stdout, r.stderr)
	}
	for name := range got {
		if len(members) > 0 && !slices.Contains(members, name) {
			delete(got, name)
		}
	}
	if rows, ok := got["findings"].([]any); ok {
		got["findings"] = slices.DeleteFunc(rows, func(row any) bool {
			m, _ := row.(map[string]any)
			return m["kind"] == "no-build-installed"
		})
	}
	return got
}

// TestAReleaseSaysWhatItsSourceSays: a project pinned to a release and one
// pinned to a folder holding the book the release was made from get the same
// verdicts from check, status, explain, tools and coverage, for a book that
// binds one key of a hand-written tool at two targets.
// Risk: a release that a project is judged by differently from its rulebook.
func TestAReleaseSaysWhatItsSourceSays(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	for _, edit := range []func(*testing.T, builtSource){taskBound, twoTargets} {
		edit(t, source)
	}
	built := source.release(t, "")
	released := newFolder(t)
	ends(t, "init from the built release", run(t, released, env, "init", "--kind", "project", "--rulebook", built.name,
		"--from", filepath.ToSlash(source.bare), "--version", built.version, "--tags", "part:base", "--publisher", "alex", "--apply"), 0, "done")
	write(t, released, "Taskfile.yml", noGateTaskfile)
	// both are Go projects: the tier table is held against a tree with a go.mod
	write(t, released, "go.mod", "module example.org/project\n")
	// the folder beside it has followed init's wiring (projectRepoOf)
	put(t, released, followedWiring())
	folder := projectRepoOf(t, bookFiles(t, source.book),
		onePin(`"name":"`+built.name+`","source":"book"`, `"part:base"`), "lint")

	for _, c := range []struct {
		args    []string
		members []string
	}{
		{args: []string{"check", "--json"}, members: []string{"findings"}},
		{args: []string{"status", "--json"}, members: []string{"parts", "kinds", "groups", "tools"}},
		{args: []string{"explain", "base.errors.1", "--json"}},
		{args: []string{"explain", "base.targets.2", "--json"}},
		{args: []string{"tools", "--json"}},
		{args: []string{"coverage", "--json"}},
	} {
		a, b := run(t, released, env, c.args...), run(t, folder, env, c.args...)
		got, want := judged(t, a, built.version, c.members), judged(t, b, built.version, c.members)
		if a.code != b.code || !reflect.DeepEqual(got, want) {
			t.Errorf("%v: the release says (exit %d)\n%s\nand its source (exit %d)\n%s", c.args, a.code, a.stdout, b.code, b.stdout)
		}
		if len(want) == 0 {
			t.Errorf("%v: nothing is compared", c.args)
		}
	}
}
