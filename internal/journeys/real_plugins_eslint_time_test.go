package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// eslintTimeBook is pnpmBook with two must rules for eslint over TypeScript and none for another tool.
func eslintTimeBook() map[string]string {
	book := pnpmBook()
	book["tools.jsonl"] = `{"description":"eslint","hand_written_presets":false,"parts":[],"tool_id":"eslint"}` + "\n"
	rule := func(n, entry string) string {
		return `{"id":"go.errors.` + n + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"files":["**/*.ts"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"bindings":[{"tool":"eslint","target":"source","entry":"` + entry + `","severity":"error","rung":0,"run_point":"push"}]}` + "\n"
	}
	book["lang/go/rules/errors.jsonl"] = rule("1", "no-var") + rule("2", "@typescript-eslint/no-explicit-any")
	return book
}

// eslintProjectSetUp is a new TypeScript project of pnpm set up with a release of eslintTimeBook made with the plugins
// in plugins: init, the lines it prints followed, and committed. It gives the project's folder and environment.
func eslintProjectSetUp(t *testing.T, plugins string) (dir string, env map[string]string) {
	t.Helper()
	env = ruleEnv(t)
	shortFolders(t, env)
	source := builtSourceOf(t, env, eslintTimeBook())
	realApproved(t, source, plugins, "eslint")
	ends(t, "preset in the book", run(t, source.book, source.env, "preset", "--apply"), 0, "done")
	built := source.release(t, "")

	dir = newFolder(t)
	put(t, dir, map[string]string{
		"package.json": `{"name":"root","private":true,"type":"module","packageManager":"` + pnpmPinned + `"}` + "\n",
		// pnpm ends an add with an error over a package whose install script the project has not decided on
		"pnpm-workspace.yaml": "strictDepBuilds: false\n",
		"tsconfig.json":       `{"compilerOptions":{"noEmit":true},"include":["src"]}` + "\n",
		"src/a.ts":            "export const a = 1;\n",
		"src/b.ts":            "export const b = 2;\n",
		".gitignore":          "node_modules/\n",
	})
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	commitAll(t, dir, env)
	args := []string{"init", "--kind", "project", "--rulebook", built.name, "--from", source.bare,
		"--version", built.version, "--tags", "part:go"}
	plan := run(t, dir, env, append(args, "--json")...)
	t.Logf("%s: init --json ended %d\n%s%s", filepath.Base(plugins), plan.code, plan.stdout, plan.stderr)
	ends(t, "init --apply", run(t, dir, env, append(args, "--apply")...), 0, "done")
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "done")

	// a printed line and an install see nothing else of the job
	home := testenv.TempDir(t)
	host := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "COREPACK_HOME=" + filepath.Join(home, "corepack"),
		"COREPACK_ENABLE_DOWNLOAD_PROMPT=0", "COREPACK_ENABLE_AUTO_PIN=0", "CI=true",
		"npm_config_store_dir=" + filepath.Join(home, "store")}
	var lines []wiringLine
	var imports, exported string
	for _, l := range wiringLines(t, plan.stdout) {
		switch {
		case l.Kind == "install" && l.Place.How == "command" && !strings.Contains(l.Text, outsideThe):
			// corepack runs the pnpm the project pins; the job has no pnpm of its own on the PATH
			line := l.Text
			if strings.HasPrefix(line, "pnpm ") {
				line = "corepack " + line
			}
			if out, err := pasted(t, dir, host, line); err != nil {
				t.Errorf("%q: %v\n%s", line, err, out)
			}
		case l.Place.How == "import":
			imports += l.Text + "\n"
		case l.Place.How == "exported":
			exported += "  " + l.Text + "\n"
		default:
			lines = append(lines, l)
		}
	}
	if imports != "" {
		put(t, dir, map[string]string{"eslint.config.mjs": imports + "\nexport default [\n" + exported + "];\n"})
	}
	out := outsidePrograms(t)
	ci, _ := follow(t, dir, ".", host, out, lines)
	out.name(t, env)
	if len(ci) > 0 {
		put(t, dir, map[string]string{".github/workflows/ci.yml": "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n" + strings.Join(ci, "")})
	}
	commitAll(t, dir, env)
	return dir, env
}

// timedCheck is check in dir and the mean time of its runs in milliseconds.
func timedCheck(t *testing.T, dir string, env map[string]string) (r result, ms int64, runs int) {
	t.Helper()
	timed := testing.Benchmark(func(b *testing.B) {
		b.Helper()
		for b.Loop() {
			r = run(t, dir, env, "check")
		}
	})
	return r, timed.NsPerOp() / 1e6, timed.N
}

// TestRealPluginsEslintTimesANewProject: check over a new TypeScript project, under the plugins of gragas-plugins'
// main and under the ones after them. gragas runs a round its plugin marks independent at most GOMAXPROCS at a time,
// so with GOMAXPROCS=1 the round runs in order. Both times are in the log, and both runs answer the same.
// Risk: a marked round answers otherwise side by side than in order.
func TestRealPluginsEslintTimesANewProject(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	before := filepath.Join(moduleRoot(), ".gragas", "real-plugins-main")
	if _, err := os.Stat(before); err != nil {
		t.Fatalf("the plugins of main were not fetched: %v", err)
	}
	// one after the other, so that neither is timed beside the other
	for _, c := range []struct{ name, plugins string }{{"main's plugins c779d70f", before}, {"plugins 2e7c53b8", plugins}} {
		dir, env := eslintProjectSetUp(t, c.plugins)
		// the first run is not timed: node and the disk are cold in it
		run(t, dir, env, "check")
		inOrder := maps.Clone(env)
		inOrder["GOMAXPROCS"] = "1"
		side, sideMS, sideRuns := timedCheck(t, dir, env)
		order, orderMS, orderRuns := timedCheck(t, dir, inOrder)
		t.Logf("%s: check over a new TypeScript project takes %d ms side by side (mean of %d) and %d ms with GOMAXPROCS=1 (mean of %d), beside the package's other tests\ncheck ended %d\n%s%s",
			c.name, sideMS, sideRuns, orderMS, orderRuns, side.code, side.stdout, side.stderr)
		if side != order {
			t.Errorf("%s: side by side check ended %d\n%s%s\nin order it ended %d\n%s%s",
				c.name, side.code, side.stdout, side.stderr, order.code, order.stdout, order.stderr)
		}
		if c.plugins == plugins && side.code != 0 {
			t.Errorf("%s: check over a new project set up by its printed lines ended %d, want 0", c.name, side.code)
		}
	}
}
