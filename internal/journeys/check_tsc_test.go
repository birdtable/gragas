package journeys

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-proc/sandbox"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestCheckReadsATscBaseInAPackageBeside: a package's tsconfig.json extends a
// base in the package beside it, which extends a file of its own folder. The
// released tsc plugin and the pinned TypeScript read all three: a rule set in
// the base is held, and it is weaker once the base loosens it.
// Risk: check does not read a shared config package, so a rule set there is
// judged by nothing, or stays held after it is turned off.
func TestCheckReadsATscBaseInAPackageBeside(t *testing.T) {
	t.Parallel()
	bundle := os.Getenv(configtest.JourneyPluginVar)
	if bundle == "" {
		t.Log("left out: no tsc plugin was fetched (" + configtest.JourneyPluginVar + " is not set); gragas-dev plugin-limits fetches it, on GitHub Actions")
		return
	}
	tscBaseBesideIsRead(t, func(t *testing.T, s builtSource) {
		t.Helper()
		tscBound(t, s, bundle)
	})
}

// tscBaseBesideIsRead runs that project over a book that install has given a
// tsc plugin and a rule bound to it.
func tscBaseBesideIsRead(t *testing.T, install func(t *testing.T, s builtSource), then ...func(t *testing.T, dir string, env map[string]string)) {
	t.Helper()
	dir, env := builtProject(t, install)
	// the plugin's program is run by the node that task tools placed
	env["PATH"] = filepath.Join(moduleRoot(), ".tools", "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
	tscPackages(t, dir)
	// check reads a config by its plugin only behind the network block, and
	// starts no program below the project: the settings name a TypeScript outside it
	tools, err := confine.Resolve(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{
		"sandbox":    "netblock",
		"tool-paths": map[string]any{rootName(t, dir): map[string]string{"tsc@6.0.3": filepath.Join(typescriptIn(t, tools), "bin", "tsc")}},
	})
	// the plugin builds a file for the root and one for each package, which
	// their configs extend; init built before packages/a was there, and gragas
	// takes the packages from git's index
	commitAll(t, dir, env)
	ends(t, "preset", run(t, dir, env, "preset", "--apply"), 0, "done")
	block, err := sandbox.Check(sandbox.Folders{}, "")
	if err != nil || !block.Network {
		t.Fatalf("sandbox.Check: %+v, %v, want a block that shuts the network", block, err)
	}

	for _, row := range []struct {
		name, strict string
		code         int
		says         []string
	}{
		{"held", "true", 0, []string{"done"}},
		{"weaker", "false", 1, []string{"base.errors.1", "tool-config", "packages/a/tsconfig.json"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			write(t, dir, "packages/tsconfig/base.json", `{"extends":"./settings.json","compilerOptions":{"strict":`+row.strict+`}}`+"\n")
			commitAll(t, dir, env)
			ends(t, "check", run(t, dir, env, "check"), row.code, row.says...)
		})
	}
	// each runs over the project as the last row left it, with the base loosened
	for _, f := range then {
		f(t, dir, env)
	}
}

// tscRuleBound binds base.errors.1 to tsc's strict beside its task binding.
func tscRuleBound(t *testing.T, s builtSource) {
	t.Helper()
	const (
		errs  = "core/base/rules/errors.jsonl"
		tools = "tools.jsonl"
		last  = `{"description":"workflow-lint"`
		bound = `{"tool":"task","target":"config","entry":"gate"`
	)
	write(t, s.book, tools, replaced(t, read(t, s.book, tools), last,
		`{"description":"tsc","hand_written_presets":false,"tool_id":"tsc"}`+"\n"+last, 1))
	write(t, s.book, errs, replaced(t, read(t, s.book, errs), bound,
		`{"tool":"tsc","target":"source","entry":"strict","value":true,"severity":"error","rung":2,"run_point":"push"},`+bound, 1))
}

// tscBound binds base.errors.1 to tsc's strict beside its task binding, and
// installs the plugin of the folder bundle in the book.
func tscBound(t *testing.T, s builtSource, bundle string) {
	t.Helper()
	tscRuleBound(t, s)
	// a copy inside the book, as a rulebook's author adds a plugin, of the two
	// files a release ships: the digest approved here is then the release's
	folder := filepath.Join("vendor", "tsc", "5.0.0")
	put(t, filepath.Join(s.book, folder), map[string]string{
		"plugin.json": read(t, bundle, "plugin.json"),
		"plugin.wasm": read(t, bundle, "plugin.wasm"),
	})
	ends(t, "plugin add", run(t, s.book, s.env, "plugin", "add", folder, "--apply"), 0, "done")
	shown := run(t, s.book, s.env, "plugin", "approve", "tsc@5.0.0")
	digest := recordDigest.FindString(shown.stdout + shown.stderr)
	if digest == "" {
		t.Fatalf("plugin approve shows no digest\n%s%s", shown.stdout, shown.stderr)
	}
	ends(t, "plugin approve", run(t, s.book, s.env, "plugin", "approve", "tsc@5.0.0", "--digest", digest, "--apply"), 0, "done")
	commitAll(t, s.book, s.env)
}

// typescriptIn copies the pinned TypeScript of tools/.node into the
// node_modules of dir and answers the package's folder there.
func typescriptIn(t *testing.T, dir string) string {
	t.Helper()
	installed := filepath.Join(moduleRoot(), "tools", ".node", "node_modules", "typescript")
	into := filepath.Join(dir, "node_modules", "typescript")
	if err := os.CopyFS(into, os.DirFS(installed)); err != nil {
		t.Fatalf("the node tools are not installed (task tools): %v", err)
	}
	return into
}

// tscPackages writes two packages into the project at dir: a, whose
// tsconfig.json extends the file gragas builds for it and then the base of the
// package tsconfig beside it, whose value wins, and the pinned TypeScript of
// tools/.node as the project's own. The root has a config too, so that its own
// unit has one to be read.
func tscPackages(t *testing.T, dir string) {
	t.Helper()
	typescriptIn(t, dir)
	put(t, dir, map[string]string{
		".gitignore":                       "node_modules\n",
		"package.json":                     `{"private":true,"devDependencies":{"typescript":"6.0.3"}}` + "\n",
		"tsconfig.json":                    `{"extends":"./.gragas/presets/tsc/tsconfig.json","compilerOptions":{"strict":true,"noEmit":true},"include":["packages/a/src"]}` + "\n",
		"packages/a/.gragas/manifest.json": `{"format":1,"kinds":[],"parts":["base"]}` + "\n",
		"packages/a/tsconfig.json":         `{"extends":["../../.gragas/presets/tsc/packages/a/tsconfig.json","../tsconfig/base.json"],"include":["src"]}` + "\n",
		"packages/a/src/a.ts":              "export const a: number = 1;\n",
		"packages/tsconfig/settings.json":  `{"compilerOptions":{"noEmit":true}}` + "\n",
	})
}
