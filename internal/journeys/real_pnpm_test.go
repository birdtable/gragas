package journeys

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// pnpmPinned is the pnpm corepack runs in these cases, the one gragas-plugins' own pnpm set pins.
const pnpmPinned = "pnpm@12.26.0+sha512.5b4e5e08e703dcbc8bfe091e747d1cf70b3449d96da39137b050cb4904f3eaa4ce3cf9e45fb09a3290a64f03d8e8b370f95b90ef9a937fd00fb39f83348345a9"

// pnpmWorkspace is one pnpm project: what its root links, and the other typescript a second member of the workspace
// puts in the same store. jiti is eslint's peer, so eslint's folder in the store carries it in its name.
type pnpmWorkspace struct{ eslint, typescript, other string }

// pnpmBook is the small book of the folder projects with one must rule for eslint and one for tsc.
func pnpmBook() map[string]string {
	book := placedBook()
	delete(book, "presets/golangci-lint/settings.yml")
	book["tools.jsonl"] = `{"description":"eslint","hand_written_presets":false,"parts":[],"tool_id":"eslint"}` + "\n" +
		`{"description":"tsc","hand_written_presets":false,"parts":[],"tool_id":"tsc"}` + "\n"
	rule := func(n, files, tool, entry, value string) string {
		return `{"id":"go.errors.` + n + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"files":["` + files + `"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"bindings":[{"tool":"` + tool + `","target":"source","entry":"` + entry + `"` + value + `,"severity":"error","rung":0,"run_point":"push"}]}` + "\n"
	}
	book["lang/go/rules/errors.jsonl"] = rule("1", "**/*.js", "eslint", "no-var", "") +
		rule("2", "**/*.ts", "tsc", "strict", `,"value":true`)
	return book
}

// pnpmChecked sets up w with a release of pnpmBook made with the plugins in plugins, installs it with pnpm, follows
// what init printed but the install lines, and gives what check says.
func pnpmChecked(t *testing.T, plugins string, w pnpmWorkspace) result {
	t.Helper()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := builtSourceOf(t, env, pnpmBook())
	for _, name := range []string{"eslint", "tsc"} {
		realApproved(t, source, plugins, name)
	}
	ends(t, "preset in the book", run(t, source.book, source.env, "preset", "--apply"), 0, "done")
	built := source.release(t, "")

	dir := newFolder(t)
	put(t, dir, map[string]string{
		"package.json": `{"name":"root","private":true,"type":"module","packageManager":"` + pnpmPinned + `",` +
			`"devDependencies":{"eslint":"` + w.eslint + `","jiti":"2.6.1","typescript":"` + w.typescript + `"}}` + "\n",
		"pnpm-workspace.yaml":     "packages:\n  - packages/*\n",
		"packages/b/package.json": `{"name":"b","private":true,"devDependencies":{"typescript":"` + w.other + `"}}` + "\n",
		"tsconfig.json":           `{"compilerOptions":{"noEmit":true},"files":["a.ts"]}` + "\n",
		"a.ts":                    "export const a = 1;\n",
		"a.js":                    "export const b = 1;\n",
		".gitignore":              "node_modules/\n",
	})
	// a printed line and an install see nothing else of the job
	home := testenv.TempDir(t)
	host := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "COREPACK_HOME=" + filepath.Join(home, "corepack"),
		"COREPACK_ENABLE_DOWNLOAD_PROMPT=0", "COREPACK_ENABLE_AUTO_PIN=0", "CI=true",
		"npm_config_store_dir=" + filepath.Join(home, "store")}
	if _, err := exec.LookPath("corepack"); err != nil {
		t.Fatalf("the case needs node with corepack on the PATH: %v", err)
	}
	if out, err := pasted(t, dir, host, "corepack pnpm install --no-frozen-lockfile"); err != nil {
		t.Fatalf("pnpm install: %v\n%s", err, out)
	}
	// what the case is about: two typescripts in the store, and eslint under a name with its peer
	for pattern, want := range map[string]int{"typescript@*": 2, "eslint@" + w.eslint + "_jiti@*": 1} {
		got, err := filepath.Glob(filepath.Join(dir, "node_modules", ".pnpm", pattern))
		if err != nil || len(got) != want {
			t.Fatalf("the store holds %v for %s, want %d: %v", got, pattern, want, err)
		}
	}

	gitIn(t, dir, env, "init", "-q", "-b", "main")
	commitAll(t, dir, env)
	args := []string{"init", "--kind", "project", "--rulebook", built.name, "--from", source.bare,
		"--version", built.version, "--tags", "part:go"}
	plan := run(t, dir, env, append(args, "--json")...)
	ends(t, "init --apply", run(t, dir, env, append(args, "--apply")...), 0, "done")
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "done")
	// pnpm has installed everything already, and follow places no line of a config that is a program: eslint's is
	// written here, the imports and then the list they are spread into
	var lines []wiringLine
	var imports, exported string
	for _, l := range wiringLines(t, plan.stdout) {
		switch {
		// what the config imports is installed as printed, but eslint and typescript stay at the versions the case links
		case l.Kind == "install" && strings.HasPrefix(l.Text, "pnpm add "):
			words := strings.Fields(l.Text)
			for i, word := range words {
				if strings.HasPrefix(word, "eslint@") {
					words[i] = "eslint@" + w.eslint
				} else if strings.HasPrefix(word, "typescript@") {
					words[i] = "typescript@" + w.typescript
				}
			}
			line := "corepack " + strings.Join(words, " ")
			if said, err := pasted(t, dir, host, line); err != nil {
				t.Fatalf("%q: %v\n%s", line, err, said)
			}
		// pnpm installed the project's own; the programs outside it are still to get
		case l.Kind == "install" && !strings.Contains(l.Text, outsideThe):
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
	ci := follow(t, dir, ".", host, out, lines)
	out.name(t, env)
	if len(ci) > 0 {
		put(t, dir, map[string]string{".github/workflows/ci.yml": "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n" + strings.Join(ci, "")})
	}
	commitAll(t, dir, env)
	r := run(t, dir, env, "check")
	t.Logf("%+v under %s: check ended %d\n%s%s", w, filepath.Base(plugins), r.code, r.stdout, r.stderr)
	return r
}

// TestRealPluginsInAPnpmWorkspaceTheLinkedVersionIsRead: a pnpm workspace whose store holds two typescripts, and
// eslint under a folder name with its peer. check takes the versions the root's links lead to. The same projects are
// checked under the plugins of gragas-plugins' main too, and what both say is in the log.
// Risk: check reads another version out of the store than the one the project runs, or none.
func TestRealPluginsInAPnpmWorkspaceTheLinkedVersionIsRead(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	before := filepath.Join(moduleRoot(), ".gragas", "real-plugins-main")
	if _, err := os.Stat(before); err != nil {
		t.Fatalf("the plugins of main were not fetched: %v", err)
	}
	for _, c := range []struct {
		name    string
		w       pnpmWorkspace
		outside []string
	}{
		{"the linked versions are served", pnpmWorkspace{eslint: "10.13.0", typescript: "6.0.3", other: "5.9.3"}, nil},
		{"the linked versions are not served", pnpmWorkspace{eslint: "9.39.1", typescript: "5.9.3", other: "6.0.3"},
			[]string{"eslint 9.39.1, installed in the folder", "tsc 5.9.3, installed in the folder"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := pnpmChecked(t, plugins, c.w)
			said := flat(r.stdout + r.stderr)
			for _, words := range c.outside {
				if !strings.Contains(said, words) {
					t.Errorf("check does not say %q", words)
				}
			}
			if c.outside != nil && r.code == 0 {
				t.Errorf("check ended 0 with a linked version outside its plugin's range")
			}
			if c.outside == nil {
				if r.code != 0 {
					t.Errorf("check ended %d over a project whose linked versions are served, want 0", r.code)
				}
				for _, words := range []string{"is outside the versions its plugin serves", "tool versions: not"} {
					if strings.Contains(said, words) {
						t.Errorf("check says %q of a project whose linked versions are served", words)
					}
				}
			}
			t.Run("under main's plugins", func(t *testing.T) {
				was := pnpmChecked(t, before, c.w)
				if c.outside == nil && was.code == 0 && r.code != 0 {
					t.Errorf("check ended 0 under main's plugins and %d under the ones after them\nunder main's:\n%s%s\nafter them:\n%s%s",
						r.code, was.stdout, was.stderr, r.stdout, r.stderr)
				}
			})
		})
	}
}
