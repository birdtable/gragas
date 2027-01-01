package journeys

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
)

// builtDepguard is the file the golangci-lint plugin itself builds in a
// project; placedPreset names the stand-in's.
const builtDepguard = ".gragas/presets/golangci-lint/.golangci.yml"

// flagInStore is placedBook with one rule more: depguard bans flag everywhere
// but the folders the project names for it.
func flagInStore() map[string]string {
	book := placedBook()
	const rules = "lang/go/rules/errors.jsonl"
	book["places.jsonl"] = `{"example":["internal/store/**"],"exempts":true,"line":"The folders that parse flags.","place_id":"flags","shape":"paths"}` + "\n"
	book[rules] += `{"id":"go.errors.5","statement":"Parse flags in one place.","strength":"must","status":"active","origin":"authored",` +
		`"files":["**/*.go"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
		`"bindings":[{"tool":"golangci-lint","target":"source","entry":"depguard","severity":"error","rung":0,"run_point":"push",` +
		`"options":{"rules":{"flags":{"files":["$all",null],"deny":[{"pkg":"flag","desc":"flags are parsed in one place"}]}}},` +
		`"fills":{"/rules/flags/files/1":"!flags|base-path"}}]}` + "\n"
	return book
}

// importingFlag is a package of its own that imports flag.
func importingFlag(name string) string {
	return "// Package " + name + " parses a flag.\npackage " + name + "\n\nimport \"flag\"\n\n// Name is a flag.\nvar Name = flag.String(\"name\", \"\", \"a name\")\n"
}

// TestRealPluginsDepguardLetsTheExcludedFolderGoAndNoOther: the built file lets flag
// be imported in the named folder of the project and nowhere else, in a project
// at the root and in one below it, in a checkout whose own path holds the
// folder. Each run has a cache of its own, so that none answers for another.
// Risk: a folder matched wherever it lies, which lets go a deeper copy, and
// everything in a checkout at such a path.
func TestRealPluginsDepguardLetsTheExcludedFolderGoAndNoOther(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	source := builtSourceOf(t, env, flagInStore())
	built := placedRelease(t, source, plugins)
	linter := realLinter(t, "golangci-lint")

	const named = "internal/store/a"
	banned := []string{"other", "x/internal/store", "internal/storex"}
	for name, project := range map[string]string{"at the root": "", "below the root": "svc"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := ownSettings(t, env)
			dir := filepath.Join(testenv.TempDir(t), "internal", "store", "repo")
			files := map[string]string{path.Join(project, "go.mod"): "module example.com/basepath" + project + "\n\ngo 1.24\n"}
			for _, folder := range append(slices.Clone(banned), named) {
				files[path.Join(project, folder, "p.go")] = importingFlag(path.Base(folder))
			}
			put(t, dir, files)
			gitIn(t, dir, env, "init", "-q", "-b", "main")
			gittest.SetConfig(t, dir, "gc.auto", "0")
			gittest.SetConfig(t, dir, "maintenance.auto", "false")
			commitAll(t, dir, env)

			at := filepath.Join(dir, project)
			ends(t, "init --apply", run(t, at, env, "init", "--kind", "project", "--rulebook", built.name, "--from", source.bare,
				"--version", built.version, "--tags", "part:go", "--apply"), 0, "done")
			places := filepath.Join(filestest.Private(t), "places.json")
			filestest.WriteFile(t, places, []byte(`{"places":{"flags":["internal/store/**"]}}`))
			ends(t, "init --places --apply", run(t, at, env, "init", "--places", places, "--apply"), 0, "done")
			ends(t, "fetch --apply", run(t, at, env, "fetch", "--apply"), 0, "done")

			want := "!${base-path}/" + path.Join(project, "internal/store") + "/**"
			if config := read(t, at, builtDepguard); !strings.Contains(config, want) {
				t.Fatalf("the built file has no %s:\n%s", want, config)
			}
			flagged(t, linter, at, project, banned, named)
			if project != "" {
				return
			}
			// an example's run: a copy that no repository holds, whose folders
			// count from the run's own
			copied := testenv.TempDir(t)
			put(t, copied, files)
			put(t, copied, map[string]string{builtDepguard: replaced(t, read(t, at, builtDepguard), "gitroot", "wd", 1)})
			flagged(t, linter, copied, project, banned, named)
		})
	}
}

// flagged runs the real golangci-lint in at with the built file and a cache of
// its own, and holds that flag is found in each banned folder of project and
// not in named.
func flagged(t *testing.T, linter, at, project string, banned []string, named string) {
	t.Helper()
	vars := []string{"PATH=" + os.Getenv("PATH"), homeKey + "=" + testenv.TempDir(t), "GOTOOLCHAIN=local", "GOLANGCI_LINT_CACHE=" + testenv.TempDir(t)}
	out, code, err := toItsEnd(t, proc.Cmd{Path: linter, Dir: at, Env: vars, Drain: 10 * time.Second, Args: []string{"run", "--allow-parallel-runners", "--config", builtDepguard,
		"--max-issues-per-linter=0", "--max-same-issues=0", "--output.text.print-issued-lines=false", "./..."}})
	if err != nil || code != 1 {
		t.Fatalf("golangci-lint in %s ended %d, %v:\n%s", at, code, err, out)
	}
	for _, folder := range banned {
		if file := path.Join(project, folder, "p.go") + ":"; !strings.Contains(out, file) {
			t.Errorf("flag in %s is not found:\n%s", folder, out)
		}
	}
	if file := path.Join(project, named, "p.go") + ":"; strings.Contains(out, file) {
		t.Errorf("flag in the named folder is found:\n%s", out)
	}
}
