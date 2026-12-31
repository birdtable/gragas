package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/dev/pinned"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// presetPlugins is the member without -write, as most tests here run it.
func presetPlugins(ctx context.Context, environ []string, src, root, built string, limit time.Duration) (n, marked int, said string, err error) {
	n, marked, _, said, err = presetPluginsRun(ctx, environ, src, root, presetOpts{built: built, limit: limit})
	return n, marked, said, err
}

// stateFake is the cmd/gragas of a module the member builds in place of
// gragas's own: plugin approve writes a file named for the plugin into the
// folder the state variable names, and is refused when it names none;
// --json preset --check answers report, a Result document. No gragas is built
// or run outside the journeys (AGENTS.md, The Go code).
func stateFake(stateVar, report string) string {
	return `package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// callLimit is stamped as gragas's own is, by the member's -call-limit.
var callLimit = ""

func main() {
	switch {
	case len(os.Args) > 3 && os.Args[1] == "plugin" && os.Args[2] == "approve":
		dir := os.Getenv(` + strconv.Quote(stateVar) + `)
		if dir == "" {
			fmt.Fprintln(os.Stderr, "the fake: no state folder is named")
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(dir, "approved-"+os.Args[3]), nil, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case len(os.Args) == 3 && os.Args[1] == "preset" && os.Args[2] == "--apply":
		settings, err := os.ReadFile(os.Getenv(` + strconv.Quote(config.ConfigVar) + `))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if !strings.Contains(string(settings), "\"programs\":{\"git\":\"") {
			fmt.Fprintln(os.Stderr, "  not ready  this needs git to name who made the change, and the settings name none: set programs.git to git's absolute path (docs/settings.md)")
			os.Exit(4)
		}
	case len(os.Args) == 4 && os.Args[1] == "--json" && os.Args[2] == "preset" && os.Args[3] == "--check":
		report := ` + strconv.Quote(report) + `
		if callLimit != "" {
			report = strings.Replace(report, "compared\",", "compared, its calls held to "+callLimit+"\",", 1)
		}
		fmt.Println(report)
	default:
		fmt.Fprintln(os.Stderr, "the fake: not a run the member makes:", os.Args[1:])
		os.Exit(2)
	}
}
`
}

// fakeReport is the fake's answer to --json preset --check: the tree's
// presets, the three the pinned plugins' manifests name, compared and the same.
const fakeReport = `{"schema": "gragas.result/v1", "command": "preset", "ended": "done", "msg": "the fake: 1 preset file compared",
"data": {"files": [{"path": "presets/golangci-lint/.golangci.yml","tool": "golangci-lint", "state": "same"}, {"path": "presets/eslint/eslint.config.js", "tool": "eslint", "state": "same"}, {"path": "presets/tsc/tsconfig.json", "tool": "tsc", "state": "same"}], "compared": 3}}`

// TestTheApprovalStaysOutOfTheAccountsStateFolder: the member runs with the state folder's variable
// set, as an account's own may be, to a folder that stands in for the
// account's. It builds a fake gragas that approves by writing into the folder
// the variable names, so the approval lands in the folder of the member's run,
// and the account's folder holds nothing after.
func TestTheApprovalStaysOutOfTheAccountsStateFolder(t *testing.T) {
	t.Parallel()
	v, src := fakeGragasModule(t)
	account := testenv.TempDir(t)
	environ := append(slices.Clone(configtest.Inherited()), v+"="+account)
	root, environ := contract3Root(t, environ)
	n, marked, said, err := presetPlugins(t.Context(), environ, src, root, "", 0)
	// The member names each pinned plugin no rule binds before the check's
	// answer, so the fake's line is the last.
	lines := strings.Split(said, "\n")
	if err != nil || n == 0 || marked == 0 || lines[len(lines)-1] != "the fake: 1 preset file compared" {
		t.Fatalf("the member over the tree with a fake gragas: %d approved, %d marked, said %q, error %v; want each pin approved, the fake's check, and the tree's marked preset held to the mark", n, marked, said, err)
	}
	left, err := os.ReadDir(account)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("the account's state folder holds %s after the member's run: its approval was not kept to the folder of its run", e.Name())
	}
}

// TestTheWriteRunsApplyNamesGitInItsSettings: task gen's step runs the member with -write, and the gragas it
// applies the presets with ends not ready (exit 4) when its settings name no git, to name who made the change.
// The fake ends so too, with the same line, so a write run whose settings name none is red here as it is on
// the tree; the check run, which never applies, needs none. Risk: task gen's preset step exits 201 on every
// change to a preset input, and passes only on a tree that has none.
func TestTheWriteRunsApplyNamesGitInItsSettings(t *testing.T) {
	t.Parallel()
	v, src := fakeGragasModule(t)
	environ := append(slices.Clone(configtest.Inherited()), v+"="+testenv.TempDir(t))
	root, environ := contract3Root(t, environ)
	_, _, wrote, said, err := presetPluginsRun(t.Context(), environ, src, root, presetOpts{write: true})
	if wrote != 0 {
		t.Fatalf("the member with -write over the tree wrote %d files; want none, the fake's apply changes nothing", wrote)
	}
	if err != nil {
		t.Fatalf("the member with -write over a fake gragas that applies only when its settings name git: error %v; want the apply to end done", err)
	}
	if lines := strings.Split(said, "\n"); lines[len(lines)-1] != "the fake: 1 preset file compared" {
		t.Errorf("the member with -write said %q; want the fake's check after the apply", said)
	}
}

// contract3Root is a root of the tree's own pins, plugins and presets, in a
// folder of the test's, with the plugin lock this gragas reads: the tree's
// plugins/lock.json once its bundles are at that contract, and until then
// one written here from the pins of tools.yaml, so the member's lock check is
// held to the lock this gragas reads and not to the tree's. environ gains the
// tree's releases folder, which the pin of the root is found in.
func contract3Root(t *testing.T, environ []string) (string, []string) {
	t.Helper()
	root := testenv.TempDir(t)
	for _, name := range []string{".gragas", "plugins", "presets"} {
		if err := os.CopyFS(filepath.Join(root, name), os.DirFS(filepath.Join("..", "..", name))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"tools.yaml"} {
		data, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pins, err := readPluginPins(mustRead(t, filepath.Join(root, "tools.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	// Until the tree's bundles are at contract 4, their manifests are
	// written here too, each with the preset its plugin makes.
	for _, p := range pins {
		file, ok := map[string]string{"ast-grep": "rules.yml", "conftest": "", "eslint": "eslint.config.js", "golangci-lint": ".golangci.yml", "tsc": "tsconfig.json"}[p.name]
		if !ok {
			t.Fatalf("%s is pinned, and this root does not say its preset", p.ref())
		}
		preset := ""
		if file != "" {
			preset = `{"requires": [], "names": ["` + file + `"], "inputs": [], "mark": true}`
		}
		manifest := filepath.Join(root, "plugins", p.name, p.version, "plugin.json")
		if _, err := os.Stat(manifest); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(manifest, []byte(toolManifest(p.name, preset)), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// A preset the fake's report compares and the tree does not hold yet
		// (the tree's are what its lock's bundles make) is placed, so -write
		// finds every file it compares.
		if strings.Contains(fakeReport, `"presets/`+p.name+"/"+file+`"`) {
			made := filepath.Join(root, "presets", p.name, file)
			if _, err := os.Stat(made); errors.Is(err, os.ErrNotExist) {
				if err := os.WriteFile(made, []byte("{}\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	// The lock is sorted by name and then version.
	slices.SortFunc(pins, func(a, b pluginPin) int { return strings.Compare(a.ref(), b.ref()) })
	entries := make([]string, 0, len(pins))
	for _, p := range pins {
		entries = append(entries, `{"name": "`+p.name+`", "version": "`+p.version+`", "source": "file:`+p.name+`", "digest": "`+p.digest+`"}`)
	}
	lock := `{"contract": 4, "plugins": [` + strings.Join(entries, ", ") + "]}\n"
	if err := os.WriteFile(filepath.Join(root, "plugins", "lock.json"), []byte(lock), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "plugins", "lock.yaml")); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	clone, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// The folder the run placed the pinned release in: the one the
	// environment names when it names one, else the clone's own.
	rels, err := pinned.Folder(clone, environ)
	if err != nil {
		t.Fatal(err)
	}
	return root, append(slices.Clone(environ), pinned.ReleasesVar+"="+rels)
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// fakeGragasModule is the state folder's variable and a module whose
// cmd/gragas is stateFake answering fakeReport, for the member to build.
func fakeGragasModule(t *testing.T) (stateVar, src string) {
	t.Helper()
	v := config.StateVar()
	if v == "" {
		t.Fatal("no variable moves the state folder on this system")
	}
	// The fake's go line is the tree's own pin: the member builds under the
	// toolchain a go.mod pins (goToolchainPin), and an older go line would be
	// a toolchain to download, which the run must not need.
	pin, err := goToolchainPin("../..")
	if err != nil || !strings.HasPrefix(pin, "go") {
		t.Fatalf("the tree's own pin is %q, error %v; want a go release", pin, err)
	}
	src = filestest.Private(t)
	writeRoot(t, src, map[string]string{
		"go.mod":             "module example.com/fake\n\ngo " + strings.TrimPrefix(pin, "go") + "\n",
		"cmd/gragas/main.go": stateFake(v, fakeReport),
	})
	return v, src
}

// TestTheMembersCallLimitIsStampedOnTheGragasItBuilds: a call limit given to
// the member is stamped on the gragas it builds as main's callLimit, and the
// member says the limit and how long preset --check ran; with none, nothing
// is stamped, and the binary holds the product's limit. Risk: a test that
// asks for its own bound runs a gragas held to the product's limit anyway, so
// load still turns a correct preset red; or the gate's own run, which asks
// none, is stamped. The row with no limit is the in-test control: the fake
// answers its plain sentence, with no limit in it.
func TestTheMembersCallLimitIsStampedOnTheGragasItBuilds(t *testing.T) {
	t.Parallel()
	v, src := fakeGragasModule(t)
	for _, row := range []struct {
		limit      time.Duration
		last, held string
	}{
		{0, "the fake: 1 preset file compared", "each plugin call held to the product's limit"},
		{2 * time.Minute, "the fake: 1 preset file compared, its calls held to 2m0s", "each plugin call held to a limit of 2m0s this run's build stamped"},
	} {
		environ := append(slices.Clone(configtest.Inherited()), v+"="+testenv.TempDir(t))
		root, environ := contract3Root(t, environ)
		_, _, said, err := presetPlugins(t.Context(), environ, src, root, "", row.limit)
		lines := strings.Split(said, "\n")
		if err != nil || lines[len(lines)-1] != row.last || !strings.HasPrefix(lines[0], "gragas preset --check ran in ") || !strings.HasSuffix(lines[0], row.held) {
			t.Errorf("the member with a call limit of %s: said %q, error %v; want its first line to end %q and its last %q", row.limit, said, err, row.held, row.last)
		}
	}
}

// The pins of tools.yaml's plugins: block and the plugin lock held to them:
// a pin that cannot be read pins nothing, and a lock that is
// not the pins is named, so the member is red before any plugin is approved.

const (
	pinObject = "7d7815d3b3337821ab5a73baddc98e3c0cdfd32a"
	pinCommit = "551279a0851e330dade85aea42de2defea493e63"
	pinDigest = "sha256:8052dcb8c388997558e6b591c357d3413a55d2fc731a2e9fd86f586411364cf9"
)

func pinLine(name, version, tag, object, commit, digest string) string {
	return "  " + name + "@" + version + ": {tag: " + tag + ", object: " + object + ", commit: " + commit + `, digest: "` + digest + `"}`
}

func TestThePluginPinsAreReadStrictly(t *testing.T) {
	good := pinLine("golangci-lint", "1.0.0", "golangci-lint/v1.0.0", pinObject, pinCommit, pinDigest)
	pins, err := readPluginPins([]byte("go: 1.27.4\n\nplugins:\n  # the release's own\n" + good + "\nnext: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pins) != 1 || pins[0] != (pluginPin{"golangci-lint", "1.0.0", "golangci-lint/v1.0.0", pinObject, pinCommit, pinDigest}) {
		t.Fatalf("the pins are %+v, want golangci-lint@1.0.0 as written", pins)
	}
	for _, c := range []struct{ name, yaml, want string }{
		{"no block", "go: 1.27.4\n", "pins no plugin"},
		{"an empty block", "plugins:\nnext: 1\n", "pins no plugin"},
		{"a second block", "plugins:\n" + good + "\nplugins:\n", "a second plugins: block"},
		{"pinned twice", "plugins:\n" + good + "\n" + good + "\n", "pinned twice"},
		{"not a pin", "plugins:\n  golangci-lint: 1.0.0\n", "is not"},
		// The version is the manifest schema's and the lock's: no leading zero.
		{"a leading zero", "plugins:\n" + pinLine("golangci-lint", "1.0.01", "golangci-lint/v1.0.01", pinObject, pinCommit, pinDigest) + "\n", "is not"},
		{"a field short", "plugins:\n  golangci-lint@1.0.0: {tag: golangci-lint/v1.0.0, object: " + pinObject + ", commit: " + pinCommit + "}\n", "has 3 fields"},
		{"fields out of order", "plugins:\n  golangci-lint@1.0.0: {object: " + pinObject + ", tag: golangci-lint/v1.0.0, commit: " + pinCommit + `, digest: "` + pinDigest + `"}` + "\n", "in that order"},
		{"another tag", "plugins:\n" + pinLine("golangci-lint", "1.0.0", "golangci-lint/v1.0.1", pinObject, pinCommit, pinDigest) + "\n", "tagged golangci-lint/v1.0.0"},
		{"a short object", "plugins:\n" + pinLine("golangci-lint", "1.0.0", "golangci-lint/v1.0.0", pinObject[:39], pinCommit, pinDigest) + "\n", "object"},
		{"an upper commit", "plugins:\n" + pinLine("golangci-lint", "1.0.0", "golangci-lint/v1.0.0", pinObject, strings.ToUpper(pinCommit), pinDigest) + "\n", "commit"},
		{"a digest of another sum", "plugins:\n" + pinLine("golangci-lint", "1.0.0", "golangci-lint/v1.0.0", pinObject, pinCommit, "sha512:"+pinDigest[7:]) + "\n", "digest"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := readPluginPins([]byte(c.yaml)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%q: error %v, want one saying %q", c.yaml, err, c.want)
			}
		})
	}
}

// toolManifest is a manifest of contract 4 of the tool, with preset as its
// preset member, or none where preset is "".
func toolManifest(tool, preset string) string {
	if preset != "" {
		preset = `, "build": ` + preset
	}
	return `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "2.0.0", "tool": "` + tool + `", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["build"], "delivery": "none", "extends": false, "warning": false, "programs": [{"id": "p", "path": "bin/p", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "sha256:` + strings.Repeat("0", 64) + `"` + preset + "}\n"
}

// A plugin's manifest is read as the engine reads it, plugin.json of
// contract 4: the tool, each built file's name and the mark. A manifest with no
// build makes none, and one that is not a manifest of contract 4 is refused,
// saying where.
func TestThePluginsPresetIsReadStrictly(t *testing.T) {
	for _, c := range []struct {
		name, preset string
		want         []pluginPreset
	}{
		{"marked", `{"requires": [], "names": ["x.yml"], "inputs": [], "mark": true}`, []pluginPreset{{tool: "x", path: "x.yml", mark: true}}},
		{"two, not marked, one in a folder", `{"requires": [], "names": ["x.yml", "conf/.x.yml"], "inputs": [], "mark": false}`, []pluginPreset{{tool: "x", path: "x.yml"}, {tool: "x", path: "conf/.x.yml"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := readPluginPreset([]byte(toolManifest("x", c.preset)))
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("%+v, %v; want %+v", got, err, c.want)
			}
		})
	}
	if got, err := readPluginPreset([]byte(toolManifest("x", ""))); len(got) != 0 || err != nil {
		t.Errorf("no build: %v, %v; want none and no error", got, err)
	}
	good := toolManifest("x", `{"requires": [], "names": ["x.yml"], "inputs": [], "mark": true}`)
	for _, c := range []struct{ name, manifest, want string }{
		{"the yaml of contract 2", "name: x\ntool: x\npreset:\n  path: x.yml\n", "is not one JSON document"},
		{"a key twice", strings.Replace(good, `"mark": true`, `"mark": true, "mark": false`, 1), "is not one JSON document"},
		{"another contract", strings.Replace(good, `"contract": 4`, `"contract": 3`, 1), "/contract"},
		{"a path out of the folder", strings.Replace(good, "x.yml", "../x.yml", 1), "/build/names/0"},
		{"a tool that is a path", strings.Replace(good, `"tool": "x"`, `"tool": "../x"`, 1), "/tool"},
		{"no mark", strings.Replace(good, `, "mark": true`, "", 1), "has no member mark"},
		{"a key the manifest lacks", strings.Replace(good, `"mark": true`, `"mark": true, "later": 1`, 1), "later"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := readPluginPreset([]byte(c.manifest)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%q: error %v, want one saying %q", c.manifest, err, c.want)
			}
		})
	}
}

// markedRoot is a root of two pinned plugins whose manifests ask for the mark:
// golangci-lint, with its preset as given, and ast-grep, whose preset is not
// there. Only the plants write files.
func markedRoot(t *testing.T, golangci string) (string, []pluginPin) {
	t.Helper()
	dir := filestest.Private(t)
	writeRoot(t, dir, map[string]string{
		"plugins/golangci-lint/2.0.0/plugin.json": toolManifest("golangci-lint", `{"requires": [], "names": ["golangci.yml"], "inputs": ["settings.yml"], "mark": true}`),
		"plugins/ast-grep/1.0.0/plugin.json":      toolManifest("ast-grep", `{"requires": [], "names": ["sgconfig.yml"], "inputs": [], "mark": true}`),
		"presets/golangci-lint/golangci.yml":      golangci,
	})
	return dir, []pluginPin{{name: "golangci-lint", version: "2.0.0"}, {name: "ast-grep", version: "1.0.0"}}
}

// TestAPinnedPluginNoRuleBindsIsSkippedAndNamed holds the skip to preset
// --check's own list: a pinned plugin whose tool the report does not
// list is skipped and named, and for every tool it lists, a preset that is
// not there and one without the mark stay red; a file the project owns is a
// listed tool's, never a skip.
func TestAPinnedPluginNoRuleBindsIsSkippedAndNamed(t *testing.T) {
	marked := "# " + model.PresetMark + "\nversion: \"2\"\n"
	golangci := presetCheckedFile{Path: "presets/golangci-lint/golangci.yml", Tool: "golangci-lint", State: "same"}
	t.Run("an unbound pinned plugin with no file passes and is named", func(t *testing.T) {
		dir, pins := markedRoot(t, marked)
		rep := &presetChecked{Files: []presetCheckedFile{golangci}, Compared: 1}
		n, skipped, err := markedPresets(dir, pins, rep)
		if err != nil || n != 1 || !slices.Equal(skipped, []string{"ast-grep"}) {
			t.Fatalf("ast-grep pinned and unlisted: %d marked, skipped %q, error %v; want golangci-lint held and ast-grep skipped", n, skipped, err)
		}
		said := presetCheck{Ended: "done", Msg: "1 preset file compared, none differs", Data: rep}.said(skipped)
		if !strings.Contains(said, "ast-grep: pinned, no rule binds it, no preset checked\n") {
			t.Errorf("the member says %q, want ast-grep named as skipped", said)
		}
	})
	// The skip is for a plugin with no file: a file at an unlisted tool's
	// path is one nothing holds, so it is red.
	t.Run("an unbound pinned plugin with a file there is red", func(t *testing.T) {
		dir, pins := markedRoot(t, marked)
		writeRoot(t, dir, map[string]string{"presets/ast-grep/sgconfig.yml": "# " + model.PresetMark + "\nruleDirs: []\n"})
		rep := &presetChecked{Files: []presetCheckedFile{golangci}, Compared: 1}
		n, skipped, err := markedPresets(dir, pins, rep)
		if err == nil || !strings.Contains(err.Error(), "presets/ast-grep/sgconfig.yml is there, and preset --check does not list ast-grep") {
			t.Errorf("ast-grep pinned and unlisted, its file there: %d marked, skipped %q, error %v; want the file named as held to nothing", n, skipped, err)
		}
	})
	// A hand-written tool's pinned plugin is skipped as hand-written, never
	// named as unbound, whether its file is there or not.
	t.Run("a hand-written tool's pinned plugin is not named as unbound", func(t *testing.T) {
		dir, pins := markedRoot(t, marked)
		writeRoot(t, dir, map[string]string{"presets/ast-grep/sgconfig.yml": "ruleDirs: []\n"})
		rep := &presetChecked{Files: []presetCheckedFile{golangci}, Compared: 1, HandWritten: []string{"ast-grep"}}
		n, skipped, err := markedPresets(dir, pins, rep)
		if err != nil || n != 1 || len(skipped) != 0 {
			t.Errorf("ast-grep hand-written and pinned: %d marked, skipped %q, error %v; want golangci-lint held and ast-grep neither skipped as unbound nor red", n, skipped, err)
		}
	})
	t.Run("a bound tool with its file missing is red", func(t *testing.T) {
		dir, pins := markedRoot(t, marked)
		rep := &presetChecked{Files: []presetCheckedFile{golangci, {Path: "presets/ast-grep/sgconfig.yml", Tool: "ast-grep", State: "differs", First: "it is not there"}}, Compared: 2}
		if _, _, err := markedPresets(dir, pins, rep); err == nil || !strings.Contains(err.Error(), "presets/ast-grep/sgconfig.yml could not be read") {
			t.Errorf("ast-grep listed with no file: error %v, want its preset named as not there", err)
		}
	})
	t.Run("a bound tool with its mark removed and a line edited is red", func(t *testing.T) {
		dir, pins := markedRoot(t, "version: \"3\"\n")
		// preset --check reads the unmarked file as the project's: it lists
		// the path under owned, not the tool under files
		rep := &presetChecked{Files: []presetCheckedFile{}, Owned: []string{golangci.Path}}
		if _, _, err := markedPresets(dir, pins, rep); err == nil || !strings.Contains(err.Error(), golangci.Path+" does not open with the mark") {
			t.Errorf("golangci-lint owned, the mark removed: error %v, want the file named as not opening with the mark", err)
		}
	})
}

// The answer of --json preset --check is read strictly: a document with no
// report is no list, and a check that is not done is said with its files.
func TestThePresetCheckAnswerIsRead(t *testing.T) {
	if _, err := readPresetCheck([]byte(fakeReport)); err != nil {
		t.Fatalf("the fake's report: %v", err)
	}
	for name, doc := range map[string]string{
		"not JSON":       "done: 1 preset file compared",
		"no data":        `{"ended": "done", "msg": "x"}`,
		"data, no files": `{"ended": "done", "msg": "x", "data": {"compared": 0}}`,
	} {
		if _, err := readPresetCheck([]byte(doc)); err == nil {
			t.Errorf("%s: read as a report, want it refused", name)
		}
	}
	c, err := readPresetCheck([]byte(`{"ended": "findings", "msg": "1 of 1 preset file differ", "data": {"files": [{"path": "presets/x/x.yml", "tool": "x", "state": "differs", "first": "line 2"}], "compared": 1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.failed(nil, nil, nil); got != "findings: 1 of 1 preset file differ\npresets/x/x.yml: differs: line 2" {
		t.Errorf("a check with findings says %q, want its sentence and the file", got)
	}
	// The verdict on the run: a report that ended done with exit 0 is read;
	// exit 0 with any other closing word is red, as a document the member
	// does not read; a failed run is red with
	// its files.
	if _, err := judgePresetCheck([]byte(fakeReport), nil, nil); err != nil {
		t.Errorf("done, exit 0: %v, want the report read", err)
	}
	findings := []byte(`{"ended": "findings", "msg": "1 of 1 preset file differ", "data": {"files": [{"path": "presets/x/x.yml", "tool": "x", "state": "differs", "first": "line 2"}], "compared": 1}}`)
	if _, err := judgePresetCheck(findings, nil, nil); err == nil || !strings.Contains(err.Error(), `exited 0, and its answer is not a report the member reads`) || !strings.Contains(err.Error(), `it ended "findings" with exit status 0`) {
		t.Errorf("findings, exit 0: error %v, want it refused, naming the closing word and the exit status", err)
	}
	if _, err := judgePresetCheck(findings, errors.New("exit status 1"), []byte("the fake said")); err == nil || !strings.Contains(err.Error(), "the presets are not what the installed plugins make: exit status 1:\nfindings: 1 of 1 preset file differ\npresets/x/x.yml: differs: line 2\nthe fake said") {
		t.Errorf("findings, exit 1: error %v, want the closing word, the file and what the run said", err)
	}
}

// FuzzReadPresetCheck holds readPresetCheck over any bytes (tests.generated.1):
// it never panics; it answers a report exactly when the document carries
// data.files, so a list it cannot read is an error and never an empty list
// that would skip every pin; the verdict on a run that exited 0 is red unless
// that report ended done; and it answers the same twice.
func FuzzReadPresetCheck(f *testing.F) {
	for _, seed := range []string{
		fakeReport,
		`{"ended": "findings", "msg": "x", "data": {"files": [{"path": "presets/x/x.yml", "tool": "x", "state": "differs", "first": "line 2"}], "compared": 1}}`,
		`{"ended": "done", "data": {"files": [], "owned": ["presets/x/x.yml"], "hand_written": ["y"]}}`,
		`{"ended": "done", "msg": "x"}`, `{"data": {"files": null}}`, `{"data": null}`, `null`, `[]`, `{"data": {"files": 5}}`, "{", "",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := readPresetCheck(data)
		if (err == nil) != (c.Data != nil && c.Data.Files != nil) {
			t.Fatalf("readPresetCheck(%q) = data %v, error %v: a report is answered exactly when it carries data.files", data, c.Data, err)
		}
		_ = c.failed(err, data, nil)
		if _, jerr := judgePresetCheck(data, nil, nil); jerr == nil && (err != nil || c.Ended != "done") {
			t.Fatalf("judgePresetCheck(%q) with exit 0 passed, and the report read %v ended %q: only a report that ended done passes", data, err, c.Ended)
		}
		again, err2 := readPresetCheck(data)
		if (err2 == nil) != (err == nil) || again.Ended != c.Ended || again.Msg != c.Msg || (again.Data == nil) != (c.Data == nil) {
			t.Fatalf("readPresetCheck(%q) answered %+v, %v and then %+v, %v", data, c, err, again, err2)
		}
	})
}

// writeRoot writes each file of files under dir by its slash path, each
// missing folder made private first, the file through filestest.WriteFile.
func writeRoot(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, p, []byte(body))
	}
}

// TestTheWriteIsThePinnedPluginsPresetsAlone holds -write's write to the files
// the pinned plugins' manifests name as their presets: a file the check
// compares that differs in the root, or is not there, is written as the run's
// copy holds it; one that is already that is left as it is, its time
// unchanged; and a file the check compares that no pinned manifest names is
// refused before anything is written, though the copy holds it, so what
// gragas prints never names a file the member writes. Risk: task gen writes
// a file outside the presets because a report named it, or rewrites a
// current tree, so re-running task gen on main gives a diff.
func TestTheWriteIsThePinnedPluginsPresetsAlone(t *testing.T) {
	stale := "# " + model.PresetMark + "\nversion: \"2\"\n"
	fresh := "# " + model.PresetMark + "\nversion: \"2\"\nlinters:\n  enable: [wrapcheck]\n"
	sg := "# " + model.PresetMark + "\nruleDirs: []\n"
	golangci := presetCheckedFile{Path: "presets/golangci-lint/golangci.yml", Tool: "golangci-lint", State: "same"}
	astGrep := presetCheckedFile{Path: "presets/ast-grep/sgconfig.yml", Tool: "ast-grep", State: "same"}
	made := testenv.TempDir(t)
	writeRoot(t, made, map[string]string{golangci.Path: fresh, astGrep.Path: sg, "AGENTS.md": "planted\n"})
	read := func(t *testing.T, dir, rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	t.Run("a file that differs is written and a current one left as it is", func(t *testing.T) {
		dir, pins := markedRoot(t, stale)
		writeRoot(t, dir, map[string]string{astGrep.Path: sg})
		then := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(astGrep.Path)), then, then); err != nil {
			t.Fatal(err)
		}
		n, err := writePresets(dir, made, pins, &presetChecked{Files: []presetCheckedFile{golangci, astGrep}, Compared: 2})
		if err != nil || n != 1 || read(t, dir, golangci.Path) != fresh {
			t.Fatalf("one preset stale, one current: %d written, error %v, golangci-lint's now %q; want the stale one alone written as the copy holds it", n, err, read(t, dir, golangci.Path))
		}
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(astGrep.Path)))
		if err != nil || !info.ModTime().Equal(then) {
			t.Errorf("the current preset after the write: %v, error %v; want it left as it was, its time %v", info, err, then)
		}
		if n, err := writePresets(dir, made, pins, &presetChecked{Files: []presetCheckedFile{golangci, astGrep}, Compared: 2}); err != nil || n != 0 {
			t.Errorf("a second run over the tree it wrote: %d written, error %v; want nothing written", n, err)
		}
	})
	t.Run("a file that is not there is written", func(t *testing.T) {
		dir, pins := markedRoot(t, fresh)
		n, err := writePresets(dir, made, pins, &presetChecked{Files: []presetCheckedFile{golangci, astGrep}, Compared: 2})
		if err != nil || n != 1 || read(t, dir, astGrep.Path) != sg {
			t.Errorf("ast-grep's preset not there: %d written, error %v; want it written as the copy holds it", n, err)
		}
	})
	t.Run("a file no pinned manifest names is refused and nothing is written", func(t *testing.T) {
		dir, pins := markedRoot(t, stale)
		n, err := writePresets(dir, made, pins, &presetChecked{Files: []presetCheckedFile{golangci, {Path: "AGENTS.md", Tool: "golangci-lint", State: "same"}}, Compared: 2})
		if err == nil || !strings.Contains(err.Error(), "preset --check compared AGENTS.md, and no pinned plugin's manifest names it") {
			t.Errorf("a report that compares AGENTS.md: %d written, error %v; want AGENTS.md named and refused", n, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("AGENTS.md in the root after the refused write: %v; want it not written", err)
		}
		if got := read(t, dir, golangci.Path); got != stale {
			t.Errorf("golangci-lint's preset after the refused write is %q; want nothing written, %q", got, stale)
		}
	})
}

func TestTheLockIsHeldToThePins(t *testing.T) {
	lock, err := hostfs.DecodePluginLock([]byte(`{"contract": 4, "plugins": [{"name": "golangci-lint", "version": "1.0.0", "source": "file:golangci-lint", "digest": "` + pinDigest + `"}]}` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	pin := pluginPin{"golangci-lint", "1.0.0", "golangci-lint/v1.0.0", pinObject, pinCommit, pinDigest}
	if got := lockAgainstPins(lock, []pluginPin{pin}); len(got) != 0 {
		t.Fatalf("the lock against its own pin: %q, want nothing", got)
	}
	other := pin
	other.digest = "sha256:" + strings.Repeat("0", 64)
	if got := lockAgainstPins(lock, []pluginPin{other}); len(got) != 1 || !strings.Contains(got[0], "plugins/lock.json holds") || !strings.Contains(got[0], "and tools.yaml pins "+other.digest) {
		t.Errorf("a pin of another digest: %q, want the lock's digest and the pin named", got)
	}
	if got := lockAgainstPins(lock, nil); len(got) != 1 || !strings.Contains(got[0], "plugins/lock.json holds") || !strings.Contains(got[0], "pins no such plugin") {
		t.Errorf("a plugin nothing pins: %q, want it named", got)
	}
	missing := pin
	missing.version = "1.0.1"
	missing.tag = "golangci-lint/v1.0.1"
	if got := lockAgainstPins(lock, []pluginPin{pin, missing}); len(got) != 1 || !strings.Contains(got[0], "plugins/lock.json does not hold it") {
		t.Errorf("a pin the lock does not hold: %q, want it named", got)
	}
}

// The member builds gragas under the toolchain go.mod pins, not the host's:
// `local` ran the machine's own go, and Homebrew's 1.24 fails
// a module that asks for 1.27 in every push tier.

func TestTheToolchainPinIsTheModulesToolchainLine(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, mod, want string }{
		{"a toolchain line", "module m\n\ngo 1.27.1\n\ntoolchain go1.27.4\n", "go1.27.4"},
		{"a go line alone, as tidy leaves it", "module m\n\ngo 1.27.4\n", "go1.27.4"},
		{"neither", "module m\n", "local"},
	} {
		src := testenv.TempDir(t)
		if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte(c.mod), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := goToolchainPin(src); err != nil || got != c.want {
			t.Errorf("%s: pin %q, error %v; want %q", c.name, got, err, c.want)
		}
	}
	got, err := goToolchainPin("../..")
	if err != nil || got == "local" || got == "" {
		t.Errorf("the tree's own pin is %q, error %v; want go.mod's toolchain line", got, err)
	}
}

func TestTheMemberBuildsUnderThePinNotTheHostsGo(t *testing.T) {
	t.Parallel()
	pinned := func(pin string) string {
		var v string
		for _, e := range append(goEnv(), "GOTOOLCHAIN="+pin) {
			if val, ok := strings.CutPrefix(e, "GOTOOLCHAIN="); ok {
				v = val // the last of a repeated name is the one go reads
			}
		}
		return v
	}
	if got := pinned("go1.27.4"); got != "go1.27.4" {
		t.Errorf("the pinned go runs under GOTOOLCHAIN=%q, want the pin", got)
	}
	raw, err := os.ReadFile("presetplugins.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	if strings.Contains(src, "goOver(") || strings.Contains(src, "goFor(") {
		t.Error("presetplugins.go runs a go command under goEnv's GOTOOLCHAIN=local: the build ignores the pin")
	}
	if n := strings.Count(src, "goPinned(ctx, environ, src, pin, "); n != 2 {
		t.Errorf("presetplugins.go runs %d go commands under the pin, want 2 (go env GOEXE and go build)", n)
	}
}

// TestAnApprovedRunThatFailsAfterItsFolderIsMadeReturnsTheError plants a failing step after the run's folder is made
// and its cleanup registered: gragas is to be built from a folder that holds no module. The error comes back with no
// run, the cleanup does not panic (a panic fails the test), and the folder is taken away.
func TestAnApprovedRunThatFailsAfterItsFolderIsMadeReturnsTheError(t *testing.T) {
	t.Parallel()
	const prefix = "gragas-approved-run-removed-test-"
	run, err := newApprovedRun(t.Context(), configtest.Inherited(), testenv.TempDir(t), filepath.Join("..", ".."), runOpts{prefix: prefix})
	if err == nil || run != nil {
		t.Fatalf("run %v, error %v: the failed build is not returned as an error", run, err)
	}
	left, globErr := filepath.Glob(filepath.Join(os.TempDir(), prefix+"*"))
	if globErr != nil || len(left) != 0 {
		t.Errorf("the run's folder is left behind: %v (%v)", left, globErr)
	}
}

// While plugins/lock.yaml holds the contract 2 bundles and there is no
// plugins/lock.json, the preset step has nothing this gragas can open: it
// says so on stderr and exits 0. The change that brings the bundles to
// contract 3 deletes the skip and these tests.
func TestThePresetStepWaitsForContract3WhenOnlyTheYAMLLockIsHeld(t *testing.T) {
	root := testenv.TempDir(t)
	if err := os.MkdirAll(filepath.Join(root, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plugins", "lock.yaml"), []byte("version: 1\nplugins: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errw strings.Builder
	if got := runPresetPlugins(t.Context(), nil, []string{"-C", root}, &out, &errw); got != exitDone {
		t.Fatalf("exit %d, want %d; stderr %q", got, exitDone, errw.String())
	}
	for _, want := range []string{"plugins/lock.yaml", "contract 2", "plugins/lock.json", "waits for the contract 3 bundles"} {
		if !strings.Contains(errw.String(), want) {
			t.Errorf("stderr %q lacks %q", errw.String(), want)
		}
	}
}

func TestThePresetStepStaysRedWithNoLockAndWithALockJSONThatFails(t *testing.T) {
	for _, c := range []struct{ name, file, body string }{
		{"neither file", "", ""},
		{"a lock.json that fails to decode", "lock.json", "{not json"},
		{"a lock.json beside a lock.yaml", "lock.json", "{not json"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := testenv.TempDir(t)
			if err := os.MkdirAll(filepath.Join(root, "plugins"), 0o755); err != nil {
				t.Fatal(err)
			}
			if c.name == "a lock.json beside a lock.yaml" {
				if err := os.WriteFile(filepath.Join(root, "plugins", "lock.yaml"), []byte("version: 1\nplugins: []\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if c.file != "" {
				if err := os.WriteFile(filepath.Join(root, "plugins", c.file), []byte(c.body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if lockWaitsForContract3(root) {
				t.Fatalf("%s: the step would skip, want it to run and fail", c.name)
			}
			var out, errw strings.Builder
			if got := runPresetPlugins(t.Context(), []string{"GITHUB_ACTIONS=true"}, []string{"-C", root}, &out, &errw); got != exitFailed {
				t.Errorf("exit %d, want %d; stderr %q", got, exitFailed, errw.String())
			}
		})
	}
}

// The preset step approves plugins, so it runs on GitHub Actions alone. The
// root holds a lock.json that does not decode: a step that runs is red over it,
// and nothing is built or approved. Risk: task gen on a developer's machine
// approves every locked plugin, or CI leaves the step out and stays green.
func TestThePresetStepRunsOnGitHubAlone(t *testing.T) {
	root := testenv.TempDir(t)
	writeRoot(t, root, map[string]string{"plugins/lock.json": "{not json", "tools.yaml": "go: 1\n"})
	for _, c := range []struct {
		name    string
		environ []string
		want    int
		says    string
	}{
		{"on GitHub it runs", []string{"CI=true", "GITHUB_ACTIONS=true"}, exitFailed, "pins no plugin"},
		{"off GitHub it is left out", nil, exitDone, "left out"},
		{"off GitHub with -write it is left out", []string{"GITHUB_ACTIONS=false"}, exitDone, "left out"},
		{"CI that is not GitHub is red", []string{"CI=true"}, exitFailed, "nothing held the presets"},
	} {
		t.Run(c.name, func(t *testing.T) {
			args := []string{"-C", root}
			if strings.Contains(c.name, "-write") {
				args = append(args, "-write")
			}
			var out, errw strings.Builder
			if got := runPresetPlugins(t.Context(), c.environ, args, &out, &errw); got != c.want || !strings.Contains(errw.String(), c.says) {
				t.Errorf("exit %d, stderr %q; want exit %d and %q", got, errw.String(), c.want, c.says)
			}
		})
	}
}
