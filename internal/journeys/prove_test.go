package journeys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/lock"
	testenv "github.com/birdtable/go-testkit"
)

// rootName is dir as gragas names a root (internal/host/fs Tree.Open): every
// link followed by confine.Resolve, then the system's own name for the folder
// by confine.Final, so a Windows 8.3 short name such as the temp folder's
// RUNNER~1 is spelled out as the long one, as it is in the root gragas keys
// tool-paths by. Where Final cannot say (errors.ErrUnsupported), the resolved
// name stands, as it does in gragas.
func rootName(t *testing.T, dir string) string {
	t.Helper()
	real, err := confine.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	name, err := confine.Final(real)
	if errors.Is(err, errors.ErrUnsupported) {
		return real
	}
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// proveBound is promoteRules with go.errors.1 bound to the standin on its
// pair 1, the pair placed at src/x.txt: the standin finds a line holding BAD.
func proveBound() string {
	const pair = `"pairs":[{"number":1,"target":"source"}]`
	return strings.Replace(promoteRules, pair,
		pair+`,"bindings":[{"tool":"standin","target":"source","entry":"no-bad","value":true,"severity":"error","rung":0,"run_point":"push","pair":1,"pair_path":"src/x.txt"}]`, 1)
}

// provePair is the files of go.errors.1's pair 1: the bad side holds BAD.
func provePair(bad string) map[string]string {
	return map[string]string{
		rulesFile:                      proveBound(),
		"tools.jsonl":                  toolRows("standin"),
		"pairs/go.errors.1/1/good.txt": "fine\n",
		"pairs/go.errors.1/1/bad.txt":  bad,
	}
}

// serveProof makes go.errors.1 of the promote rulebook at dir bound to the
// standin on its pair, bad the pair's bad side, and installs and approves the
// standin plugin, which reads its findings from the standin program and writes
// a preset (Prove runs only a plugin that generates one), by do:
// each argument list is one command of the binary run in dir (a crash seed
// hands in its child, whose clock is fixed, so every root holds the same
// history). The settings file at config names the program at standin@1.4.2
// for dir, from a folder of its own, as a pinned find asks: the program the
// kit installs there, by the name the system runs it by (standin.exe on
// Windows, which starts no program file without it), under dir as gragas
// names its root (rootName: confine.Resolve, then the system's own name, so a
// short name such as RUNNER~1 is spelled out on Windows; arch.ports.24).
func serveProof(t *testing.T, dir, config, bad string, do func(args ...string) result) {
	t.Helper()
	serveProofWith(t, dir, config, proofBy{good: "fine\n", bad: bad, prog: "./internal/host/tool/testdata/standin/prog"}, do)
}

// serveOwnProof is serveProof of a rulebook that binds its own go.errors.1 to
// the standin (standinBook): its rule file and its tools stand as they are.
func serveOwnProof(t *testing.T, dir, config string, do func(args ...string) result) {
	t.Helper()
	put(t, dir, map[string]string{"pairs/go.errors.1/1/good.txt": "fine\n", "pairs/go.errors.1/1/bad.txt": "BAD\n"})
	installStandin(t, dir, config, proofBy{prog: "./internal/host/tool/testdata/standin/prog"}, do)
}

// proofBy is what serveProofWith proves by: the pair's two sides, more members
// of the manifest, each ending in ", ", the program built as the standin,
// what writes beside it what it reads, nil for nothing, and whether the
// manifest leaves code_configs out, where it else has an empty list.
type proofBy struct {
	good, bad, members, prog string
	beside                   func(tools string)
	unlisted                 bool
}

// serveProofWith is serveProof by by.
func serveProofWith(t *testing.T, dir, config string, by proofBy, do func(args ...string) result) {
	t.Helper()
	pair := provePair(by.bad)
	pair["pairs/go.errors.1/1/good.txt"] = by.good
	put(t, dir, pair)
	installStandin(t, dir, config, by, do)
}

// installStandin installs and approves the standin plugin of by in the
// rulebook at dir and names its program in the settings file at config.
func installStandin(t *testing.T, dir, config string, by proofBy, do func(args ...string) result) {
	t.Helper()
	module, err := os.ReadFile(pluginBuild(t))
	if err != nil {
		t.Fatal(err)
	}
	configs := `"code_configs": [], `
	if by.unlisted {
		configs = ""
	}
	manifest := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries", "findings", "build"], "delivery": "none", "extends": false, "warning": false, ` + configs + by.members +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "build": {"requires": [], "names": ["standin.conf"], "inputs": [], "mark": true, "own": "project.conf"}, "wasm": "` + sha256Of(module) + `"}` + "\n"
	put(t, filepath.Join(dir, authorFolder), map[string]string{"plugin.json": manifest, "plugin.wasm": string(module)})
	physical := rootName(t, dir)
	tools, err := confine.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := testenv.Build(by.prog).Install(t, tools, "standin")
	if by.beside != nil {
		by.beside(tools)
	}
	addSettings(t, config, map[string]any{"tool-paths": map[string]any{physical: map[string]string{"standin@1.4.2": program}}})
	if r := do("plugin", "add", authorFolder, "--apply"); r.code != 0 {
		t.Fatalf("plugin add: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	shown := do("plugin", "approve", "standin@1.0.0")
	m := recordDigest.FindString(shown.stdout + shown.stderr)
	if m == "" {
		t.Fatalf("plugin approve shows no digest\n%s%s", shown.stdout, shown.stderr)
	}
	if r := do("plugin", "approve", "standin@1.0.0", "--digest", m, "--apply"); r.code != 0 {
		t.Fatalf("plugin approve: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// proveProject is the promote rulebook with go.errors.1 bound to the standin
// and the standin plugin installed, at 80 columns.
func proveProject(t *testing.T, bad string) (dir string, env map[string]string) {
	t.Helper()
	dir, env = promoteRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	serveProof(t, dir, env["GRAGAS_CONFIG"], bad, func(args ...string) result { return run(t, dir, env, args...) })
	return dir, env
}

// proveGolden runs args in dir as a pipe at 80 columns, holds the exit to
// code, and the transcript, the run's id masked, to the golden prove-name-80.
func proveGolden(t *testing.T, dir string, env map[string]string, name string, code int, args ...string) result {
	t.Helper()
	r := run(t, dir, env, args...)
	if r.code != code {
		t.Errorf("%v: exit %d, want %d\n%s%s", args, r.code, code, r.stdout, r.stderr)
	}
	uitest.Golden(t, "prove-"+name+"-80", recordMasked(args, r))
	return r
}

// gridAt is proof/grid.json in dir, "" when there is none.
func gridAt(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "proof", "grid.json"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// TestProveShowsItsCasesWritesTheGridWithApplyAndShowsItAgain: the dry run
// names the case and the file and ends declined (6) writing nothing; --apply
// runs the pair through the standin, writes proof/grid.json and ends done (0);
// a second dry run has nothing to do, and --show prints the grid, done. Risk:
// a proof that writes on a dry run, or a grid the show cannot read back.
func TestProveShowsItsCasesWritesTheGridWithApplyAndShowsItAgain(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "BAD\n")
	proveGolden(t, dir, env, "show-none", 4, "prove", "--show")
	proveGolden(t, dir, env, "declined", 6, "prove")
	if gridAt(t, dir) != "" {
		t.Fatal("the dry run wrote proof/grid.json")
	}
	proveGolden(t, dir, env, "done", 0, "prove", "--apply")
	grid := gridAt(t, dir)
	if !strings.Contains(grid, `"go.errors.1#`) || !strings.Contains(grid, `"pass"`) {
		t.Fatalf("proof/grid.json holds no passing cell of go.errors.1:\n%s", grid)
	}
	proveGolden(t, dir, env, "current", 0, "prove")
	proveGolden(t, dir, env, "show-done", 0, "prove", "--show")
	if gridAt(t, dir) != grid {
		t.Error("a dry run or --show changed proof/grid.json")
	}
}

// TestProveRunsAPluginThatNamesNoConfigFilesOnlyAtALevelGiven: with a manifest
// that has no code_configs, --apply with no level runs nothing, says why and
// both ways on, writes no passing cell and ends findings (1); the same line
// with --level isolated proves the pair and ends done (0); a line with no
// level after it, with nothing changed, has nothing to run: it keeps the cell
// and ends done. Risk: a rulebook whose plugins have no list yet is run with
// no level chosen, or cannot be proven at all.
func TestProveRunsAPluginThatNamesNoConfigFilesOnlyAtALevelGiven(t *testing.T) {
	t.Parallel()
	dir, env := promoteRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	by := proofBy{good: "fine\n", bad: "BAD\n", prog: "./internal/host/tool/testdata/standin/prog", unlisted: true}
	serveProofWith(t, dir, env["GRAGAS_CONFIG"], by, func(args ...string) result { return run(t, dir, env, args...) })
	ends(t, "prove --apply", run(t, dir, env, "prove", "--apply"), 1, "findings",
		"standin: not run: its plugin does not name the config files", "--level sandboxed", "--level isolated")
	if grid := gridAt(t, dir); strings.Contains(grid, `"pass"`) {
		t.Errorf("a run with no level wrote a passing cell:\n%s", grid)
	}
	ends(t, "prove --apply --level isolated", run(t, dir, env, "prove", "--apply", "--level", "isolated"), 0, "done",
		"no example was weighed by its name")
	grid := gridAt(t, dir)
	if !strings.Contains(grid, `"pass"`) {
		t.Fatalf("proof/grid.json holds no passing cell:\n%s", grid)
	}
	ends(t, "prove --apply again", run(t, dir, env, "prove", "--apply"), 0, "done", "0 cases run, 1 cell kept")
	if gridAt(t, dir) != grid {
		t.Errorf("a run with no level changed proof/grid.json:\n%s", gridAt(t, dir))
	}
}

// TestProveEndsFindingsOnAPairItsToolDoesNotJudge: a bad side the standin
// finds nothing in fails its cell, and the run ends findings (1), naming the
// show; --show says the same. Risk: a failed cell that ends done.
func TestProveEndsFindingsOnAPairItsToolDoesNotJudge(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "fine too\n")
	proveGolden(t, dir, env, "findings", 1, "prove", "--apply")
	if !strings.Contains(gridAt(t, dir), `"fail"`) {
		t.Errorf("proof/grid.json holds no failed cell:\n%s", gridAt(t, dir))
	}
	proveGolden(t, dir, env, "show-findings", 1, "prove", "--show")
}

// TestProveAtTheSandboxedLevelWithNoSandboxIsNotRunSandboxMissing: with no
// sandbox setting, the build reaches no sandbox on any system, so prove
// --apply --level sandboxed, through the real ports (the host's sandbox
// adapter, not a stand-in), runs nothing, writes the cell not run, sandbox
// missing, says the sandbox's own line and ends findings (1) on the fix. The
// sandbox's line is held by the platform's refusal it wraps
// (port.ErrUnavailable), not by its reason, which is the sandbox's to word. The book's tested set names the
// standin's version: with none, the version is found by running the tool,
// which at sandboxed needs the very sandbox that is missing, and a cell is
// never written without its version. The runners of every system run it,
// Windows natively among them. Risk: a machine with no sandbox that proves a
// cell at sandboxed, or a missing sandbox that fails the run instead of
// naming the cell.
func TestProveAtTheSandboxedLevelWithNoSandboxIsNotRunSandboxMissing(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "BAD\n")
	put(t, dir, map[string]string{"rulebook.json": withTested(t, read(t, dir, "rulebook.json"), "standin 1.4.2")})
	ends(t, "prove --apply --level sandboxed", run(t, dir, env, "prove", "--apply", "--level", "sandboxed"), 1, "findings",
		"not run, sandbox missing", "this platform cannot serve that", "prove it again on a machine that gives the sandbox")
	if grid := gridAt(t, dir); !strings.Contains(grid, `"reason": "sandbox missing"`) || strings.Contains(grid, `"pass"`) {
		t.Errorf("proof/grid.json holds no cell not run for the sandbox, or a pass:\n%s", grid)
	}
}

// TestProveOnARulebookWithNoBindingHasNothingToProve: done, nothing to prove,
// and no grid written. Risk: a rulebook with nothing bound told it is not
// ready, or handed an empty grid.
func TestProveOnARulebookWithNoBindingHasNothingToProve(t *testing.T) {
	t.Parallel()
	dir, env := promoteRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	proveGolden(t, dir, env, "nothing", 0, "prove", "--apply")
	if gridAt(t, dir) != "" {
		t.Error("a rulebook with nothing to prove has a grid")
	}
}

// TestProveWithNoToolOfTheTestedSetIsNotReady: with the standin's program
// named nowhere, no tool of the tested set is here, and the run ends not
// ready (4) on gragas tools, writing nothing. Risk: a proof that writes a
// grid of cells it could not run, or ends done.
func TestProveWithNoToolOfTheTestedSetIsNotReady(t *testing.T) {
	t.Parallel()
	dir, env := promoteRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	settings, err := os.ReadFile(env["GRAGAS_CONFIG"])
	if err != nil {
		t.Fatal(err)
	}
	serveProof(t, dir, env["GRAGAS_CONFIG"], "BAD\n", func(args ...string) result { return run(t, dir, env, args...) })
	filestest.WriteFile(t, env["GRAGAS_CONFIG"], settings)
	// The find names the places it tried, whose length is the system's, so the
	// ending is held by what it says and not by a golden.
	r := run(t, dir, env, "prove", "--apply")
	said := strings.Join(strings.Fields(r.stdout), " ")
	for _, want := range []string{
		"standin: its cells are kept as they stand: standin >=1.0.0 <2.0.0 is not found; tried",
		"or name it under tool-paths in the settings file or in the tools file",
		"not ready no tool the book binds can be run on this machine: standin gragas tools",
	} {
		if r.code != 4 || !strings.Contains(said, want) {
			t.Errorf("exit %d, %q does not say %q", r.code, said, want)
		}
	}
	if gridAt(t, dir) != "" {
		t.Error("a run with no tool here wrote proof/grid.json")
	}
}

// TestProveAtTheSandboxedLevelWithNoSandboxOrTestedSetIsNotReady: with no
// tested set, the standin's version is found by running it, which at
// sandboxed needs the sandbox this build never reaches. The tool is never run
// below the level asked, so the run ends not ready (4) on gragas tools, says
// the level needs a sandbox to find the standin's version, and writes no
// grid. Risk: a version asked outside the sandbox the run was held to, or a
// missing sandbox told as a missing plugin.
func TestProveAtTheSandboxedLevelWithNoSandboxOrTestedSetIsNotReady(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "BAD\n")
	proveGolden(t, dir, env, "sandboxed-unversioned", 4, "prove", "--apply", "--level", "sandboxed")
	if gridAt(t, dir) != "" {
		t.Error("a run with no version to prove at wrote proof/grid.json")
	}
}

// TestProveWhileAnotherRunWritesInTheRootIsBusy: another run holds the run
// lock of the project's root, since a time its note records; prove --apply
// ends busy (3) naming the lock, its time and the line to type again, and
// writes nothing. The plugin's add and approval, writing runs in the root,
// made the lock's file, so the test takes the lock by finding it, not by
// naming it. Each scratch folder holds its own lock, so the root's is what
// keeps two proofs apart. The ending names the root's path, whose length is
// the system's, and the look caps its width, so where it wraps is the
// system's too: it is held by what it says, not by a golden. Risk: two proofs
// at once writing one grid.
func TestProveWhileAnotherRunWritesInTheRootIsBusy(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "BAD\n")
	runLocks, err := filepath.Glob(filepath.Join(appFolders(t, env).State, "*.run.lock"))
	if err != nil || len(runLocks) == 0 {
		t.Fatalf("the plugin's add and approval left run locks %q (%v), want the one of the root", runLocks, err)
	}
	for _, held := range runLocks {
		l, terr := lock.Take(held, held+".holder")
		if terr != nil {
			t.Fatalf("take the run lock: %v", terr)
		}
		t.Cleanup(func() { _ = l.Release() })
		// the note a holder writes, at a second the test can name
		filestest.WriteFile(t, held+".holder", []byte(fmt.Sprintf(`{"pid":%d,"since":"2026-05-17T06:40:00Z"}`+"\n", os.Getpid())))
	}
	r := run(t, dir, env, "prove", "--apply")
	ends(t, "prove --apply", r, 3, "busy", "another gragas run is writing in",
		"is held by another run since 2026-05-17T06:40:00Z", "let it finish, then run this again: gragas prove --apply")
	if gridAt(t, dir) != "" {
		t.Error("a busy run wrote proof/grid.json")
	}
}

// TestProveBesideAWriterThatHoldsOnlyTheRootLockIsBusy: another writer holds
// the root lock of the project's root, since a time its note records, and
// leaves the run lock free, as a write that takes the root lock alone does.
// The run begins, and prove --apply finds the root lock held when it takes it
// to write: it ends busy (3), naming the root lock, its time and the line to
// type again, and writes nothing. The test above holds the run lock, so its
// run ends busy before prove takes the root lock; this one reaches the busy
// ending of prove's own lock. The plugin's add and approval made the lock's
// file, so the test takes it by finding it. Risk: a proof beside a writer that
// ends on another word, or writes the grid under it.
func TestProveBesideAWriterThatHoldsOnlyTheRootLockIsBusy(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "BAD\n")
	rootLocks, err := filepath.Glob(filepath.Join(appFolders(t, env).State, "*.root.lock"))
	if err != nil || len(rootLocks) == 0 {
		t.Fatalf("the plugin's add and approval left root locks %q (%v), want the one of the root", rootLocks, err)
	}
	for _, held := range rootLocks {
		l, terr := lock.Take(held, held+".holder")
		if terr != nil {
			t.Fatalf("take the root lock: %v", terr)
		}
		t.Cleanup(func() { _ = l.Release() })
		// the note a holder writes, at a second the test can name
		if err := os.WriteFile(held+".holder", []byte(fmt.Sprintf(`{"pid":%d,"since":"2026-05-17T06:40:00Z"}`+"\n", os.Getpid())), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := run(t, dir, env, "prove", "--apply")
	ends(t, "prove --apply", r, 3, "busy", "the root lock could not be taken: the root lock of",
		"is held by another run since 2026-05-17T06:40:00Z", "let it finish, then run this again: gragas prove --apply")
	if gridAt(t, dir) != "" {
		t.Error("a busy run wrote proof/grid.json")
	}
}

// TestProveRefusesALevelAndAWordItDoesNotKnow: --level takes isolated or
// sandboxed, and a filter word must name a rule or a part of the book; each
// other ends usage (2) on the command's help and writes no grid. Risk: a
// mistyped filter that proves nothing and ends done.
func TestProveRefusesALevelAndAWordItDoesNotKnow(t *testing.T) {
	t.Parallel()
	dir, env := proveProject(t, "BAD\n")
	for name, args := range map[string][]string{
		"usage-level": {"prove", "--level", "pair"},
		"usage-word":  {"prove", "go.nothing.9"},
	} {
		proveGolden(t, dir, env, name, 2, args...)
		if gridAt(t, dir) != "" {
			t.Errorf("%v: a usage error wrote proof/grid.json", args)
		}
	}
}

// TestAStoredProofOfOtherInputsIsProvedBackToItsBytes: a grid whose cells
// state other inputs than the book gives is older than what it was proven on,
// so check ends findings (1) and names the prove line, and prove --apply
// writes the grid back byte for byte, after which check says what it said
// before. The exit of that first check is the fixture's own and is not held
// to a number: the check after the second proof is held to it. Risk: a stored
// proof of other inputs read as current, or one that a new proof does not
// bring back.
func TestAStoredProofOfOtherInputsIsProvedBackToItsBytes(t *testing.T) {
	t.Parallel()
	dir, env := standinBook(t, "true")
	serveOwnProof(t, dir, env["GRAGAS_CONFIG"], func(args ...string) result { return run(t, dir, env, args...) })
	// check with no base ref is refused before it shows a finding
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	const stale = "older than what it was proven on"
	said := func(r result) string { return recordRun.ReplaceAllString(r.stdout+r.stderr, "run${1}<id>") }
	ends(t, "prove", run(t, dir, env, "prove", "--apply"), 0, "done")
	grid := gridAt(t, dir)
	if !strings.Contains(grid, `"pass"`) {
		t.Fatalf("proof/grid.json holds no passing cell:\n%s", grid)
	}
	current := run(t, dir, env, "check")
	// its closing line counts the proof findings, so it did judge
	if got := flat(current.stdout + current.stderr); !strings.Contains(got, "proof finding") || strings.Contains(got, stale) {
		t.Fatalf("check of the grid just proven: exit %d, want a judgement that calls nothing older:\n%s", current.code, said(current))
	}
	other := regexp.MustCompile(`"inputs": "sha256:[0-9a-f]{64}"`).ReplaceAllString(grid, `"inputs": "sha256:`+strings.Repeat("a", 64)+`"`)
	if other == grid {
		t.Fatalf("no cell's inputs were changed:\n%s", grid)
	}
	put(t, dir, map[string]string{"proof/grid.json": other})
	ends(t, "check of other inputs", run(t, dir, env, "check"), 1, stale, "gragas prove --apply")
	ends(t, "prove again", run(t, dir, env, "prove", "--apply"), 0, "done")
	if got := gridAt(t, dir); got != grid {
		t.Errorf("the second proof wrote another grid:\n%s\nwant:\n%s", got, grid)
	}
	if again := run(t, dir, env, "check"); again.code != current.code || said(again) != said(current) {
		t.Errorf("check after the second proof: exit %d\n%s\nwant exit %d\n%s", again.code, said(again), current.code, said(current))
	}
}

// TestAProofOfAPinnedCheckerStoredInTheOldFormIsProvedAgain: the old key of a
// binding's checker was the digest of the files in checkers/<name>/ and no
// more, which is the key of the book's own checker still. So a grid proven
// while the row is the book's own is the grid stored for that checker in the
// old form once the row takes it from the import the book pins. check ends
// findings (1) naming the rule and the prove line, that line ends done, and
// check then says what it said before. Risk: a proof of code a consumer loads
// from a pinned rulebook, read as current whatever the pin names.
func TestAProofOfAPinnedCheckerStoredInTheOldFormIsProvedAgain(t *testing.T) {
	t.Parallel()
	const own = `{"licence":"MIT","name":"wrap-plugin","publisher":"alex","tests":"testdata","tool":"standin"}` + "\n"
	const taken = `{"from":"shared-go","licence":"MIT","name":"wrap-plugin","publisher":"alex","tests":"testdata","tool":"standin"}` + "\n"
	dir, env := standinBook(t, "true")
	pin := `{"imports":[{"content_hash":"t2:` + strings.Repeat("a", 64) + `","other_rulebook":"shared-go",` +
		`"source":"https://example.com/shared-go.git","takes":["part:ui"],"version":"2.0.0"}],`
	write(t, dir, "rulebook.json", strings.Replace(read(t, dir, "rulebook.json"), "{", pin, 1))
	editRule(t, dir, "go.errors.1", map[string]any{"bindings": []map[string]any{{
		"tool": "standin", "target": "source", "entry": "no-bad", "value": true, "checker": "wrap-plugin",
		"severity": "error", "rung": 0, "run_point": "push", "pair": 1, "pair_path": "src/x.txt",
	}}})
	put(t, dir, map[string]string{"checkers.jsonl": own, "checkers/wrap-plugin/testdata/a.txt": "a case\n"})
	ends(t, "validate", validateRun(t, dir, "80", "--apply"), 0, "done")
	serveOwnProof(t, dir, env["GRAGAS_CONFIG"], func(args ...string) result { return run(t, dir, env, args...) })
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	const stale = "older than what it was proven on"
	said := func(r result) string { return recordRun.ReplaceAllString(r.stdout+r.stderr, "run${1}<id>") }
	ends(t, "prove", run(t, dir, env, "prove", "--apply"), 0, "done")
	old := gridAt(t, dir)
	if !strings.Contains(old, `"pass"`) {
		t.Fatalf("proof/grid.json holds no passing cell:\n%s", old)
	}
	current := run(t, dir, env, "check")
	if got := flat(current.stdout + current.stderr); !strings.Contains(got, "proof finding") || strings.Contains(got, stale) {
		t.Fatalf("check of the grid just proven: exit %d, want a judgement that calls nothing older:\n%s", current.code, said(current))
	}
	put(t, dir, map[string]string{"checkers.jsonl": taken})
	ends(t, "check of the old key", run(t, dir, env, "check"), 1, "go.errors.1", stale, "gragas prove --apply")
	ends(t, "prove again", run(t, dir, env, "prove", "--apply"), 0, "done")
	if got := gridAt(t, dir); got == old || !strings.Contains(got, `"pass"`) {
		t.Errorf("the second proof wrote no new passing cell:\n%s", got)
	}
	if again := run(t, dir, env, "check"); again.code != current.code || said(again) != said(current) {
		t.Errorf("check after the second proof: exit %d\n%s\nwant exit %d\n%s", again.code, said(again), current.code, said(current))
	}
}

// TestProveWithNoPluginSaysWhatItHasAndRefusesWhatItDoesNotKnow is the push's
// journey of prove (smoke.txt): it approves no plugin, so it runs on any
// machine. On a rulebook with nothing bound, --show ends not ready (4) with
// the line that proves, the dry run has nothing to prove, and a level or a
// word prove does not know ends usage (2). None writes a grid. Risk: prove
// breaks in the built binary and a push learns it from CI alone.
func TestProveWithNoPluginSaysWhatItHasAndRefusesWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	dir, env := promoteRepo(t), ruleEnv(t)
	env["COLUMNS"] = "80"
	ends(t, "prove --show", run(t, dir, env, "prove", "--show"), 4, "no proof grid yet", "gragas prove --apply")
	ends(t, "prove", run(t, dir, env, "prove"), 0, "done", "nothing to prove")
	ends(t, "prove --level pair", run(t, dir, env, "prove", "--level", "pair"), 2, "--level is isolated or sandboxed")
	ends(t, "prove go.nothing.9", run(t, dir, env, "prove", "go.nothing.9"), 2, "names no rule and no part of the rulebook")
	if gridAt(t, dir) != "" {
		t.Error("a dry run, --show or a refusal wrote proof/grid.json")
	}
}
