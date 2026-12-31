package journeys

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// The crash injection of every writing command (store.recovery.2).
// gate/crash.json names each command of the tree that writes;
// a workload row is a command line that cmd/gragas-crash run runs as
// cmd/gragas wires it, over a seeded root, with the writer and the journal
// counted, and stopped at a numbered boundary to be killed with SIGKILL.
// After the kill, gragas journal recover --apply runs in the same child, and
// the root must be the root before the command or the root a whole run of it
// leaves, with no run open. internal/cli/root holds the list to the registry.

// crashListFile is the crash list, from the module root.
const crashListFile = "gate/crash.json"

// minPoints is the fewest kill points a workload states: one in each stage a
// run of a command numbers, before-intent, after-intent, between-files and
// after-record.
const minPoints = 4

// crashCommandParts is how many tests the workloads are cut into, so that CI
// can give them to different jobs.
const crashCommandParts = 6

// A workload is one row of the crash list that is crash-injected. Name is what
// its subtest and its golden are called (named).
type workload struct {
	Name    string   `json:"-"`
	Command string   `json:"command"`
	Seed    string   `json:"seed"`
	Args    []string `json:"args"`
	Points  int      `json:"points"`
}

// workloads are the crash list's workload rows; none fails, since the list
// then kills nothing.
func workloads(t *testing.T) []workload {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(moduleRoot(), filepath.FromSlash(crashListFile)))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Crash []workload `json:"crash"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%s: %v", crashListFile, err)
	}
	out := slices.DeleteFunc(doc.Crash, func(w workload) bool { return w.Args == nil })
	for _, w := range out {
		if w.Points < minPoints {
			t.Fatalf("%s: %s kills at %d points, fewer than one in each of the %d stages", crashListFile, w.Command, w.Points, minPoints)
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s holds no workload, so no command is killed", crashListFile)
	}
	return named(out)
}

// A commandRoot is one run's folders: the root the command works in, its
// environment, and the state folder its lock and journal live in.
type commandRoot struct {
	// offRunner holds the root's lines as a run off a CI runner would, for the
	// test of that.
	offRunner  bool
	dir, state string
	env        map[string]string
	// tags are the tags the child's one commit carries (gragas-crash run
	// -tag): the child starts no git, so a git tag in the root is not read.
	tags []string
	// releases is the folder, from the root, the child reads every rulebook
	// source from (gragas-crash run -releases), "" for none.
	releases string
	// noRecord is that the command keeps no history line, and may write a
	// history file as a file as any other (gragas-crash run -no-record).
	noRecord bool
	// folder is a folder of the root the command writes as a root of its own,
	// with a journal of its own, "" for none: the author's, for plugin record.
	folder string
	// judged is whether the last recovery's check found a run in the
	// journal to judge.
	judged bool
	// readLeft is whether the last check found the kill had left a lone
	// read's run open.
	readLeft bool
}

// seedSwitch gives a switch what it reads: the release it leaves in the cache,
// and a baseline of a rule its map moves, both there before the kills.
func (r *commandRoot) seedSwitch(t *testing.T, w workload) {
	t.Helper()
	if w.Seed != "switchable" {
		return
	}
	if res := r.runTo(t, nil, "fetch", "--apply"); res.code != 0 {
		t.Fatalf("fetch --apply: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	// the record is written as gragas baseline writes it: making it from a
	// report would take a plugin that reads one
	put(t, r.dir, map[string]string{".gragas/baseline.jsonl": legacyRecord})
}

// seeded is a root of w's seed with an environment of its own: the account's
// git identity, the settings naming git, and fresh state and cache folders.
func seeded(t *testing.T, w workload) *commandRoot {
	t.Helper()
	var dir string
	switch w.Seed {
	case "empty":
		dir = newFolder(t)
	case "tables", "tables-by-hand", "exported", "explored":
		// init makes the tables, in the crash child below
		dir = newFolder(t)
	case "fixture":
		// a folder with an older file of the fixture: the write replaces it
		// and adds the others
		dir = newFolder(t)
		put(t, dir, map[string]string{fixtureOut + "README.md": "An older fixture.\n"})
	case "tagged":
		dir = historyRepo(t, "")
	case "unwritten":
		dir = boundRepo(t)
	case "proved", "bundled", "installed", "recorded":
		dir = promoteRepo(t)
	case "project":
		// a project that pins the check journeys' book from a folder, with
		// no skip or baselines file yet: waive adds the first skip and
		// baseline records the first baseline
		dir = projectRepo(t, "gate")
	case "project-tags":
		// the same project with a book that declares one tag the pin does
		// not hold, which tags add puts in it
		dir = projectRepoOf(t, serviceBook(), bookPin, "gate")
	case "behind", "placed":
		dir = behindRepo(t, nextRelease(t, parentFiles(t)))
	case "switchable":
		dir = switchableRepo(t)
	case "archivable":
		dir = archivableRepo(t)
	case "waiting":
		// the next release also turns std.errors.1 louder. Both releases ship
		// the plugin of its tool: a rule waits for a tool the release places
		// a file for, and for no other. The rules of fixture-parent are of the
		// part std, so the pin names it beside go
		old := shipping(t, parentFiles(t))
		next := nextRelease(t, old)
		moveRule(t, next, "std.errors.1", `"severity":"warning"`, `"severity":"error"`)
		dir = behindRepoOf(t, old, next)
		upgradePin(t, dir, "https://rules.example.test/parent.git", "0.9.0", "std")
		skipping(t, dir, "std.errors.3")
	default:
		t.Fatalf("%s: the seed %q is none the journey knows", w.Command, w.Seed)
	}
	env := ruleEnv(t)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", ""
	root := &commandRoot{dir: dir, state: appFolders(t, env).State, env: env, noRecord: w.Seed == "fixture"}
	if slices.Contains([]string{"behind", "waiting", "switchable", "archivable", "placed"}, w.Seed) {
		root.releases = "../releases"
	}
	root.seedSwitch(t, w)
	root.seedArchive(t, w)
	root.seedWaiting(t, w)
	root.seedPlugin(t, w)
	root.seedPlaced(t, w)
	if w.Seed == "tables" {
		if r := root.runTo(t, nil, append(append([]string{"init"}, initFlags()...), "--part", "go", "--apply")...); r.code != 0 {
			t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	if w.Seed == "exported" || w.Seed == "explored" {
		// a rulebook as tables with its pages or its explorer written, then a
		// second rule: the next write adds to the folder and replaces in it
		first := []string{"docs", "--profile", "docusaurus", "--out", "pages"}
		if w.Seed == "explored" {
			first = []string{"explorer", "--packaging", "iframe", "--out", "site"}
		}
		rule := []string{"rule", "new", "--concern", "go.errors", "--strength", "must", "--apply", "--statement"}
		for _, line := range [][]string{
			append(append([]string{"init"}, initFlags()...), "--part", "go", "--apply"),
			append(slices.Clone(rule), "Return errors, do not panic."),
			first,
			append(slices.Clone(rule), "Wrap an error once."),
		} {
			if r := root.runTo(t, nil, line...); r.code != 0 {
				t.Fatalf("%v: exit %d\n%s%s", line, r.code, r.stdout, r.stderr)
			}
		}
	}
	if w.Seed == "tagged" {
		// a rulebook that tagged its release v1.0.0, which withdraw holds
		// a release to
		root.tags = []string{"v1.0.0"}
	}
	if w.Seed == "tables-by-hand" {
		// a rulebook init writes as tables in the crash child, so each root
		// holds the same history, then a line written by hand in two files:
		// validate --apply has both to rewrite
		if res := root.runTo(t, nil, append(append([]string{"init"}, initFlags()...), "--apply")...); res.code != 0 {
			t.Fatalf("init --apply: exit %d\n%s%s", res.code, res.stdout, res.stderr)
		}
		for _, name := range []string{"dimensions.jsonl", "tags.jsonl"} {
			byHand(t, filepath.Join(dir, name))
		}
	}
	if w.Seed == "unwritten" {
		// the plugin that writes golangci-lint's preset, installed in the
		// crash child so each root holds the same history
		servePresets(t, dir, func(args ...string) result { return root.runTo(t, nil, args...) })
	}
	if w.Seed == "proved" {
		// the standin bound and installed in the crash child, so each root
		// holds the same history, with a pair whose bad side it finds
		serveProof(t, dir, env["GRAGAS_CONFIG"], "BAD\n", func(args ...string) result { return root.runTo(t, nil, args...) })
	}
	if w.Seed == "unwritten" {
		// a binding is in the rulebook and its preset file is not: preset
		// has something to write only where the file is not there
		if err := os.Remove(presetOf(dir)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return root
}

// seedPlaced gives the placed seed what it holds beyond a project behind its
// release. Any other seed is left as it is.
func (r *commandRoot) seedPlaced(t *testing.T, w workload) {
	t.Helper()
	if w.Seed != "placed" {
		return
	}
	// a project after an upgrade, with no baseline, no holds file and no
	// harness file, then two placed files its lock holds, one with gragas's
	// line at its top
	if res := r.runTo(t, nil, "upgrade", "--apply"); res.code != 0 {
		t.Fatalf("upgrade --apply: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	placeFiles(t, r.dir)
}

// seedWaiting gives the waiting seed its row: the plugin that writes
// golangci-lint's file, placed in the project, then the upgrade that leaves the
// louder rule waiting, both in the crash child, so each root holds the same
// history. Any other seed is left as it is.
func (r *commandRoot) seedWaiting(t *testing.T, w workload) {
	t.Helper()
	if w.Seed != "waiting" {
		return
	}
	do := func(args ...string) result { return r.runTo(t, nil, args...) }
	servePresetsWired(t, r.dir, do, "golangci-lint", placedWiring)
	if res := do("upgrade", "--apply"); res.code != 0 {
		t.Fatalf("upgrade --apply: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
}

// behindRepo is a project whose pin and lock are at release 0.9.0 of the
// parent stand-in, with next as release 1.0.0 and a skip of the rule that
// release retires. The
// pin names a URL, the same in every root, and the crash child answers it from
// the folder releases beside the root: inside it, each release's rulebook.json
// would be a second rulebook of the project.
func behindRepo(t *testing.T, next map[string]string) string {
	t.Helper()
	return behindRepoOf(t, parentFiles(t), next)
}

// shipping is files with the stand-in as golangci-lint's plugin and the file it
// places: the plugin seedWaiting installs, byte for byte, so its yes holds for
// the release's.
func shipping(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	out := maps.Clone(files)
	module := configtest.StandinWasm(t)
	manifest := servedManifest(servedPlugin{"golangci-lint", "golangci-lint", `"build"`, placedWiring}, module)
	out["plugins/golangci-lint/1.0.0/plugin.json"], out["plugins/golangci-lint/1.0.0/plugin.wasm"] = manifest, string(module)
	out["presets/golangci-lint/"+presetFile] = "the lines of the release\n"
	return out
}

// behindRepoOf is behindRepo with old as release 0.9.0.
func behindRepoOf(t *testing.T, old, next map[string]string) string {
	t.Helper()
	base := testenv.TempDir(t)
	dir := filepath.Join(base, "root")
	// the pin is written over below, and put makes its folder
	files := map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": "{}\n"}
	releases := map[string]string{}
	for v, release := range map[string]map[string]string{"0.9.0": old, "1.0.0": next} {
		for name, body := range release {
			releases["releases/"+v+"/"+name] = body
		}
		releases["releases/"+v+".tag"] = "release fixture-parent " + v + "\n\nfingerprint: " + fingerprintOf(t, release) + "\n"
	}
	put(t, dir, files)
	put(t, base, releases)
	upgradePin(t, dir, "https://rules.example.test/parent.git", "0.9.0")
	skipping(t, dir, "std.errors.3")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	return dir
}

// placeFiles puts two placed files in the project at dir, one with gragas's
// line at its top, and their digests in its lock.
func placeFiles(t *testing.T, dir string) {
	t.Helper()
	const below = ".gragas/presets/standin/"
	files := map[string]string{
		below + "bare.conf":   "level: 1\n",
		below + "marked.conf": "# Generated by gragas from the rulebook. Regenerate it, never change it by hand.\nlevel: 2\n",
	}
	put(t, dir, files)
	rows := make([]string, 0, len(files))
	for _, name := range slices.Sorted(maps.Keys(files)) {
		rows = append(rows, `{"digest":"sha256:`+hex.EncodeToString(sumOf(files[name]))+`","path":`+strconv.Quote(name)+`}`)
	}
	lock := filepath.Join(".gragas", "lock.json")
	write(t, dir, lock, replaced(t, read(t, dir, lock), `"tools":[]`, `"tools":[`+strings.Join(rows, ",")+`]`, 1))
}

// byHand rewrites the file at path as a person would, with a space the
// canonical form has not: after the first brace of a table's line, or after the
// first colon of a document laid out over lines. A file it cannot change fails
// the test, so no seed proves one file less without saying so.
func byHand(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	was := string(data)
	now := strings.Replace(was, `{"`, `{ "`, 1)
	if now == was {
		now = strings.Replace(was, `": `, `":  `, 1)
	}
	if now == was {
		t.Fatalf("nothing to change by hand in %s", path)
	}
	filestest.WriteFile(t, path, []byte(now))
}

// boundRepo is the promote book with go.errors.2 active and bound to
// golangci-lint's errorlint, written by hand into its rules file.
func boundRepo(t *testing.T) string {
	t.Helper()
	dir := promoteRepo(t)
	const may = `"strength":"may","status":"proposed","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}]`
	bound := strings.Replace(may, `"proposed"`, `"active"`, 1) +
		`,"bindings":[{"tool":"golangci-lint","target":"source","entry":"errorlint","value":true,"severity":"error","rung":1,"run_point":"commit"}]`
	rules := strings.Replace(promoteRules, may, bound, 1)
	if rules == promoteRules {
		t.Fatal("the fixture's may rule was not bound")
	}
	put(t, dir, map[string]string{rulesFile: rules, "tools.jsonl": toolRows("golangci-lint")})
	return dir
}

// child is the crash child's binary over this root: it starts in the root,
// in the isolated environment with this root's variables on top.
func (r *commandRoot) child() *testenv.Binary {
	// The env as the system the child is built for reads it (placed): on Windows,
	// where appdirs reads only LOCALAPPDATA and USERPROFILE, a raw env would put
	// every child's lock and journal in one shared folder.
	env := placed(r.env)
	kv := make([]string, 0, len(env))
	for _, k := range slices.Sorted(maps.Keys(env)) {
		kv = append(kv, k+"="+env[k])
	}
	return testenv.Build("cmd/gragas-crash").Dir(r.dir).Env(kv...)
}

// run is the child's run mode with the root's tags.
func (r *commandRoot) run() []string {
	out := []string{"run"}
	for _, n := range r.tags {
		out = append(out, "-tag", n)
	}
	if r.releases != "" {
		out = append(out, "-releases", r.releases)
	}
	if r.noRecord {
		out = append(out, "-no-record")
	}
	return out
}

// runTo runs the command line to its end in the child, with the run mode's
// flags before --.
func (r *commandRoot) runTo(t testing.TB, flags []string, line ...string) result {
	t.Helper()
	r.heldLine(t, line)
	res := r.child().Run(append(append(append(r.run(), flags...), "--"), line...)...)
	if res.Code == -1 {
		t.Fatalf("could not run gragas-crash:\n%s", res.Stderr)
	}
	return result{stdout: res.Stdout, stderr: res.Stderr, code: res.Code}
}

// plantedStop is where a planted run stops: its first file written, its
// intent never journalled.
var plantedStop = regexp.MustCompile(`^stopped [0-9]+ planted$`)

// pointLine is a boundary the child says once a run ends.
var pointLine = regexp.MustCompile(`^point (\d+) (before-intent|after-intent|between-files|after-record)$`)

// boundariesOf reads the stage of each boundary from a whole run's stderr.
func boundariesOf(t *testing.T, res result) []string {
	t.Helper()
	var out []string
	for line := range strings.SplitSeq(res.stderr, "\n") {
		m := pointLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if m[1] != strconv.Itoa(len(out)) {
			t.Fatalf("the child said %q, not boundary %d", line, len(out))
		}
		out = append(out, m[2])
	}
	return out
}

// A holder is a child stopped at a boundary and still alive, so whatever it
// holds, its lock among it, it holds until end kills it.
type holder struct {
	run *testenv.Running
	at  int
}

// killAt starts the command line, waits for the child to say it stopped at
// boundary at, and kills it with SIGKILL.
func (r *commandRoot) killAt(t *testing.T, at int, stage string, plant string, line ...string) {
	t.Helper()
	r.start(t, at, stage, plant, line...).end(t)
}

// stopAt starts the command line and waits for the child to stop at
// boundary at, and leaves it there.
func (r *commandRoot) stopAt(t *testing.T, at int, stage string, line ...string) holder {
	t.Helper()
	return r.start(t, at, stage, "", line...)
}

// start runs the child to its stop: boundary at, or with a plant, the
// planted stop.
func (r *commandRoot) start(t *testing.T, at int, stage string, plant string, line ...string) holder {
	t.Helper()
	r.heldLine(t, line)
	flags := append(r.run(), "-stop", strconv.Itoa(at))
	if plant != "" {
		flags = append(flags, "-plant", plant)
	}
	// The holder outlives start, so the deadline is the test's to end.
	ctx, cancel := context.WithTimeout(t.Context(), killDeadline)
	t.Cleanup(cancel)
	run, err := r.child().Start(ctx, append(append(flags, "--"), line...)...)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("stopped %d %s", at, stage)
	says := func(line string) bool { return line == want }
	if plant != "" {
		want = "stopped <n> planted"
		says = plantedStop.MatchString
	}
	var said []string
	found := false
	sc := bufio.NewScanner(run.Stderr())
	for !found && sc.Scan() {
		found = says(sc.Text())
		if !found {
			said = append(said, sc.Text())
		}
	}
	if !found {
		_ = run.Kill()
		ended := run.Wait()
		t.Fatalf("boundary %d: the child never said %q; it said %q, and ended with code %d: %s", at, want, said, ended.Code, ended.Stderr)
	}
	return holder{run: run, at: at}
}

// end kills the stopped child with SIGKILL, as a crash would end it.
func (h holder) end(t *testing.T) {
	t.Helper()
	if err := h.run.Kill(); err != nil {
		t.Fatal(err)
	}
	if res := h.run.Wait(); res.Code != -1 {
		t.Fatalf("boundary %d: the child was not ended by the kill: code %d", h.at, res.Code)
	}
}

// snapshot is every file of the root but git's, by slash path, with the hex
// SHA-256 of its bytes.
func (r *commandRoot) snapshot(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, e := range repotest.ListOrNone(t, r.dir, "") {
		if e.Dir || slices.Contains(strings.Split(path.Dir(e.Path), "/"), ".git") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(r.dir, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatalf("%s: %v", e.Path, err)
		}
		sum := sha256.Sum256(data)
		out[e.Path] = hex.EncodeToString(sum[:])
	}
	return out
}

// hasJournal is whether any root's file journal, its .files/journal, is under
// the root's state folder.
func (r *commandRoot) hasJournal(t *testing.T) bool {
	t.Helper()
	found := false
	if _, err := os.Stat(r.state); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	for _, e := range repotest.ListOrNone(t, r.state, "") {
		if !e.Dir && path.Base(e.Path) == "journal" && strings.HasSuffix(path.Dir(e.Path), ".files") {
			found = true
		}
	}
	return found
}

// runs is each run of the root's journal as journal list --json reads them
// through the Journal port, run in the child over this root as cmd/gragas
// runs it. The checker never reads the fields of a line, so a form of the
// line that moves cannot blind it, and a journal the port refuses fails the
// test.
func (r *commandRoot) runs(t *testing.T) []listedRun {
	t.Helper()
	if r.folder != "" {
		return append(r.whole().runs(t), r.inFolder().runs(t)...)
	}
	res := r.runTo(t, nil, "journal", "list", "--json")
	var l struct {
		Runs []listedRun `json:"runs"`
	}
	if res.code != 0 {
		t.Fatalf("journal list --json exited %d: the journal could not be read through the port\n%s%s", res.code, res.stdout, res.stderr)
	}
	if err := json.Unmarshal([]byte(res.stdout), &l); err != nil {
		t.Fatalf("journal list --json printed %q, not a listing: %v", res.stdout, err)
	}
	for _, run := range l.Runs {
		if run.Run == "" || run.State == "" {
			t.Fatalf("journal list --json listed %+v, not a run and its state", run)
		}
	}
	return l.Runs
}

// openRuns is the runs the root's journal holds with no close.
func (r *commandRoot) openRuns(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, run := range openOf(r.runs(t)) {
		out = append(out, run.Run)
	}
	slices.Sort(out)
	return out
}

// whole is one workload run whole in a fresh root: the root before, the
// root after, and the stage of each boundary it numbered.
type whole struct {
	before, after map[string]string
	stages        []string
}

func runWhole(t *testing.T, w workload) whole {
	t.Helper()
	r := seeded(t, w)
	before := r.snapshot(t)
	res := r.runTo(t, nil, w.Args...)
	if res.code != 0 {
		t.Fatalf("%s: the whole run exited %d\n%s%s", w.Command, res.code, res.stdout, res.stderr)
	}
	out := whole{before: before, after: r.snapshot(t), stages: boundariesOf(t, res)}
	if len(out.stages) == 0 || sameFiles(out.before, out.after) {
		t.Fatalf("%s: the whole run numbered %d boundaries and changed the root %t: it proves nothing", w.Command, len(out.stages), !sameFiles(out.before, out.after))
	}
	if open := r.openRuns(t); len(open) > 0 {
		t.Fatalf("%s: the whole run left %v open", w.Command, open)
	}
	return out
}

// sameFiles is whether two snapshots are one.
func sameFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// endState says which end a root is: "before", "after", or how it is
// neither.
func endState(got map[string]string, w whole) string {
	switch {
	case sameFiles(got, w.before):
		return "before"
	case sameFiles(got, w.after):
		return "after"
	}
	var diff []string
	for p, sum := range got {
		if sum != w.before[p] && sum != w.after[p] {
			diff = append(diff, p+" is neither its before nor its after")
		}
	}
	for p := range w.after {
		if _, ok := got[p]; !ok && w.before[p] != "" {
			diff = append(diff, p+" is gone")
		}
	}
	slices.Sort(diff)
	if len(diff) == 0 {
		diff = []string{"some files are before the command and some after it"}
	}
	return strings.Join(diff, "; ")
}

// killPoints is the boundaries to kill at: points of them, taking each stage
// in turn so every stage that has boundaries is hit, or every boundary when
// all is set. With seed 0 they are fixed, the middle boundary of each stage
// first, and the last boundary of a run that keeps no record counts as the
// one after it, as commandsAtPart judges it; with a seed they are drawn.
func killPoints(seed uint64, stages []string, points int, all bool) []int {
	by := map[string][]int{}
	var order []string
	for at, s := range stages {
		if seed == 0 && at == len(stages)-1 && !slices.Contains(stages, "after-record") {
			s = "after-record"
		}
		if by[s] == nil {
			order = append(order, s)
		}
		by[s] = append(by[s], at)
	}
	if all {
		points = len(stages)
	}
	// A seeded draw, so a failure can name its points; not a secret.
	r := configtest.NewDraw(seed ^ 0x5bd1e995)
	rows := make([][]int, len(order))
	for i, s := range order {
		rows[i] = by[s]
		if seed == 0 {
			rows[i] = middleFirst(by[s])
			continue
		}
		r.Shuffle(len(by[s]), func(i, j int) { by[s][i], by[s][j] = by[s][j], by[s][i] })
	}
	out := roundRobin(points, rows)
	slices.Sort(out)
	return out
}

// commandsAtPart is one part of the crash injection of the workloads of
// gate/crash.json, those spreadWorkloads gives it. Each is killed with SIGKILL
// at boundaries over its stages, fixed, or drawn from a seed (at least its
// points, every boundary under task crash), then recovered by journal recover --apply: the
// root is the root before the command or after a whole run of it, the recovery
// ends done (so the kill left no lock held), and no run is open. Where the kill
// left a read's run, the next run of the command and its dry run also clear it,
// each over a root killed the same way. A failure names the seed and the
// boundary. Risk: a writing command that leaves a root half written, or a run
// open, when it dies between two of its effects.
func commandsAtPart(t *testing.T, part int) {
	t.Helper()
	seed, count := crashSettings(t)
	all := count > shortPoints
	for _, w := range spreadWorkloads(workloads(t), crashCommandParts)[part] {
		t.Run(w.Name, func(t *testing.T) {
			t.Parallel()
			whole := runWhole(t, w)
			at := killPoints(seed, whole.stages, w.Points, all)
			if len(at) < w.Points {
				t.Fatalf("%s numbers %d boundaries, fewer than its %d points", w.Command, len(whole.stages), w.Points)
			}
			for _, s := range []string{"before-intent", "after-intent", "between-files", "after-record"} {
				// a run that writes no record (preset) has no boundary after one
				if !slices.Contains(whole.stages, s) {
					continue
				}
				if !slices.ContainsFunc(at, func(n int) bool { return whole.stages[n] == s }) {
					t.Errorf("seed %d: no kill point of %s falls %s", seed, w.Command, s)
				}
			}
			t.Logf("crash %s: seed %d, boundaries %v of %d (%s go test ./internal/journeys -run '^%s$' runs them again)",
				w.Command, seed, at, len(whole.stages), rerunWith(seed, count), t.Name())
			judged, proved := make([]bool, len(at)), make([]bool, len(at))
			t.Run("kills", func(t *testing.T) {
				for i, n := range at {
					t.Run(fmt.Sprintf("killed %s at boundary %d", whole.stages[n], n), func(t *testing.T) {
						t.Parallel()
						r := seeded(t, w)
						r.killAt(t, n, whole.stages[n], "", w.Args...)
						stage := whole.stages[n]
						if n == len(whole.stages)-1 && !slices.Contains(whole.stages, "after-record") {
							// a run with no record ends on its last file: nothing is
							// left open after it, as after a record
							stage = "after-record"
						}
						bad := recovered(t, r, whole, stage)
						if r.readLeft {
							bad = append(bad, nextClears(t, w, whole, n, whole.stages[n])...)
						}
						judged[i], proved[i] = r.judged, r.judged && len(bad) == 0
						if len(bad) > 0 {
							t.Error(strings.Join(bad, "\n"))
						}
					})
				}
			})
			// zero boundaries proved is a red, not a pass: a checker that
			// found no run to judge proved nothing
			j, p := trues(judged), trues(proved)
			t.Logf("crash %s: killed at %d boundaries, %d with a run to judge, %d proved", w.Command, len(at), j, p)
			if p == 0 {
				t.Errorf("seed %d: %s was killed at %d boundaries and none left a run in the journal that the checker proved", seed, w.Command, len(at))
			}
		})
	}
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart1 is part
// 1 of the crash injection of the writing commands (commandsAtPart).
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart1(t *testing.T) {
	t.Parallel()
	commandsAtPart(t, 0)
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart2 is part
// 2 of the crash injection of the writing commands (commandsAtPart).
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart2(t *testing.T) {
	t.Parallel()
	commandsAtPart(t, 1)
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart3 is part
// 3 of the crash injection of the writing commands (commandsAtPart).
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart3(t *testing.T) {
	t.Parallel()
	commandsAtPart(t, 2)
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart4 is part
// 4 of the crash injection of the writing commands (commandsAtPart).
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart4(t *testing.T) {
	t.Parallel()
	commandsAtPart(t, 3)
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart5 is part
// 5 of the crash injection of the writing commands (commandsAtPart).
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart5(t *testing.T) {
	t.Parallel()
	commandsAtPart(t, 4)
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart6 is part
// 6 of the crash injection of the writing commands (commandsAtPart).
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfterPart6(t *testing.T) {
	t.Parallel()
	commandsAtPart(t, 5)
}

// spreadWorkloads deals whole workloads to n parts by their points: the one
// with the most first, each to the part that has the fewest so far. No row is
// listed by hand, so a new one lands in a part.
func spreadWorkloads(rows []workload, n int) [][]workload {
	parts, points := make([][]workload, n), make([]int, n)
	for _, w := range slices.SortedStableFunc(slices.Values(rows), func(a, b workload) int { return b.Points - a.Points }) {
		i := slices.Index(points, slices.Min(points))
		parts[i], points[i] = append(parts[i], w), points[i]+w.Points
	}
	return parts
}

// spreadProblems is what keeps parts from being the whole of rows: each
// workload in exactly one part, the parts' points adding up to the list's, and
// no part empty, whose test would pass with nothing killed.
func spreadProblems(rows []workload, parts [][]workload) []string {
	var problems []string
	in, sum, want := map[string]int{}, 0, 0
	for i, part := range parts {
		if len(part) == 0 {
			problems = append(problems, fmt.Sprintf("part %d takes no workload", i+1))
		}
		for _, w := range part {
			in[w.Name]++
			sum += w.Points
		}
	}
	for _, w := range rows {
		want += w.Points
		if in[w.Name] != 1 {
			problems = append(problems, fmt.Sprintf("%s is in %d parts, want 1", w.Name, in[w.Name]))
		}
	}
	if sum != want {
		problems = append(problems, fmt.Sprintf("the parts hold %d kill points, want %d", sum, want))
	}
	return problems
}

// TestTheCommandCrashPartsTakeEveryWorkloadOnce counts the cut of the writing
// commands' workloads without a kill, from the crash list alone. Plants: a part
// left out and a workload in two parts. Risk: a cut that drops or repeats a
// workload, so a command is never killed.
func TestTheCommandCrashPartsTakeEveryWorkloadOnce(t *testing.T) {
	t.Parallel()
	rows := workloads(t)
	parts := spreadWorkloads(rows, crashCommandParts)
	for _, p := range spreadProblems(rows, parts) {
		t.Error(p)
	}
	for i, part := range parts {
		points := 0
		for _, w := range part {
			points += w.Points
		}
		t.Logf("part %d: %d workloads, %d kill points", i+1, len(part), points)
	}
	if t.Failed() {
		return // the plants are made from a sound cut
	}
	twice := slices.Clone(parts)
	twice[1] = append(slices.Clone(twice[1]), parts[0][0])
	for _, c := range []struct {
		name, want string
		parts      [][]workload
	}{
		{"a part left out", parts[crashCommandParts-1][0].Name + " is in 0 parts", parts[:crashCommandParts-1]},
		{"a workload in two parts", parts[0][0].Name + " is in 2 parts", twice},
	} {
		if got := strings.Join(spreadProblems(rows, c.parts), "\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s: judged %q, want %q", c.name, got, c.want)
		}
	}
}

// trues is how many of bs are true.
func trues(bs []bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

// recovered is what is wrong with a killed root, none when it holds: the
// journal held what it must at the kill (no run before the intent, the one
// run to recover after it and before the record, at most that one once the
// record is written), journal recover --apply ends done (a lock still held
// ends it busy), and the root is before or after with no run open.
func recovered(t *testing.T, r *commandRoot, w whole, stage string) []string {
	t.Helper()
	var bad []string
	if stage != "before-intent" && !r.hasJournal(t) {
		// the child's journal is not where the root reads it: openRuns would read an empty folder
		bad = append(bad, "killed "+stage+", no journal is under the root's state folder "+r.state)
	}
	held, in := r.openRuns(t), r.holding(t)
	switch {
	case stage == "before-intent" && len(held) != 0:
		bad = append(bad, fmt.Sprintf("killed before the intent, the journal holds %v open", held))
	case (stage == "after-intent" || stage == "between-files") && len(held) != 1:
		bad = append(bad, fmt.Sprintf("killed %s, the journal holds %v open, want the one run journal recover rolls back", stage, held))
	case stage == "after-record" && len(held) > 1:
		bad = append(bad, fmt.Sprintf("killed after the record, the journal holds %v open, want the run or none", held))
	}
	r.readLeft = false
	if len(held) > 0 {
		open := openOf(r.runs(t))
		r.readLeft = stage != "held" && readsRun(open)
		t.Logf("%s: open at the kill: %v, a read's: %t", stage, held, r.readLeft)
		bad = append(bad, judgeReader(stage, open, in.runTo(t, nil, reader))...)
	}
	rec := in.runTo(t, nil, "journal", "recover", "--apply")
	if rec.code != 0 {
		bad = append(bad, fmt.Sprintf("journal recover --apply exited %d after the kill (a lock still held ends it busy)\n%s%s", rec.code, rec.stdout, rec.stderr))
	}
	if len(held) > 0 {
		read := in.runTo(t, nil, reader)
		said := read.stdout + read.stderr
		// a root put back before init or migrate holds no rulebook to read:
		// the reader refuses (exit 5) saying so, and names no open run
		noBook := read.code == 5 && strings.Contains(said, "no rulebook.json here") && !strings.Contains(said, "journal recover")
		// a root put back before validate --apply holds its lines written by
		// hand again: the reader reads it and ends on findings (exit 1)
		byHandStill := read.code == 1 && strings.Contains(said, "edited by hand")
		if read.code != 0 && !noBook && !byHandStill {
			bad = append(bad, fmt.Sprintf("killed %s and recovered, gragas %s exited %d, want it read\n%s", stage, reader, read.code, said))
		}
	}
	if end := endState(r.snapshot(t), w); end != "before" && end != "after" {
		bad = append(bad, "after the kill and the recovery the root is neither before nor after the command: "+end)
	}
	after := map[string]string{}
	for _, run := range r.runs(t) {
		after[run.Run] = run.State
	}
	r.judged = len(after) > 0
	if !r.judged && stage != "before-intent" {
		// killed past the intent, the run was journalled: a journal that lists
		// no run is a checker with no run to judge, and red
		bad = append(bad, "killed "+stage+", the journal lists no run after the recovery: the checker has no run to judge")
	}
	for _, run := range slices.Sorted(maps.Keys(after)) {
		if after[run] == "open" {
			bad = append(bad, fmt.Sprintf("after the recovery run %s is open", run))
		}
	}
	return bad
}

// reader is the reading command a killed root is read with, before and
// after its recovery: validate reads the rulebook and its history file, which
// every writing command's run may have left half written.
const reader = "validate"

// checkRecovered fails the test with what recovered finds.
func checkRecovered(t *testing.T, r *commandRoot, w whole, stage string) {
	t.Helper()
	if bad := recovered(t, r, w, stage); len(bad) > 0 {
		t.Error(strings.Join(bad, "\n"))
	}
}

// TestTheCommandCrashCheckerGoesRedOnItsPlants: the checker, recovered, is
// held to planted failures on the first workload, each beside a control
// that passes it (gates.plants.1). Planted: a write path that writes its
// first file before it journals anything of the run, its intent first
// (store.consistency.4), so recovery has nothing to roll back; and a lock
// still held, a run of the command stopped and not killed, so journal
// recover ends busy. The control is the same command killed unplanted at
// its first boundary between files. The refusal: the child refuses a plant
// it does not know. Risk: a checker that passes every root and so proves
// nothing.
func TestTheCommandCrashCheckerGoesRedOnItsPlants(t *testing.T) {
	t.Parallel()
	w := workloads(t)[0]
	whole := runWhole(t, w)
	between := slices.Index(whole.stages, "between-files")
	if between < 0 {
		t.Fatalf("%s numbers no boundary between files", w.Command)
	}
	t.Run("a write before the intent", func(t *testing.T) {
		t.Parallel()
		planted := seeded(t, w)
		planted.killAt(t, -1, "", "intent-late", w.Args...)
		if bad := recovered(t, planted, whole, "planted"); len(bad) == 0 {
			t.Error("the planted write before the intent passed the checker")
		}
	})
	t.Run("a lock still held", func(t *testing.T) {
		t.Parallel()
		held := seeded(t, w)
		holder := held.stopAt(t, between, whole.stages[between], w.Args...)
		bad := recovered(t, held, whole, "held")
		holder.end(t)
		if !slices.ContainsFunc(bad, func(b string) bool { return strings.Contains(b, "journal recover --apply exited") }) {
			t.Errorf("a recovery under a lock still held passed the checker: %q", bad)
		}
		if slices.ContainsFunc(bad, func(b string) bool { return strings.HasPrefix(b, "held with ") }) {
			t.Errorf("a reader beside a run still writing did not end busy: %q", bad)
		}
	})
	t.Run("the control", func(t *testing.T) {
		t.Parallel()
		clean := seeded(t, w)
		clean.killAt(t, between, whole.stages[between], "", w.Args...)
		checkRecovered(t, clean, whole, whole.stages[between])
		if !clean.judged {
			t.Error("the control was not judged: the journal listed no run after the recovery")
		}
	})
	t.Run("a journal that lists no run", func(t *testing.T) {
		// what a reader blind to the journal's form sees: the
		// root recovered, then its journal emptied, is red for having no run
		// to judge, whatever else the empty journal fails (the open run the
		// kill left is not listed either)
		t.Parallel()
		blind := seeded(t, w)
		blind.killAt(t, between, whole.stages[between], "", w.Args...)
		if bad := recovered(t, blind, whole, whole.stages[between]); len(bad) > 0 {
			t.Fatalf("the root before the plant failed the checker:\n%s", strings.Join(bad, "\n"))
		}
		emptyJournals(t, blind.state)
		bad := recovered(t, blind, whole, whole.stages[between])
		if blind.judged || !slices.ContainsFunc(bad, func(s string) bool { return strings.Contains(s, "no run to judge") }) {
			t.Errorf("over an emptied journal the checker was judged %t and said %q; want it red for having no run to judge", blind.judged, bad)
		}
	})
	t.Run("an unknown plant is refused", func(t *testing.T) {
		t.Parallel()
		if res := seeded(t, w).runTo(t, []string{"-plant", "nonsense"}, w.Args...); res.code != 2 {
			t.Errorf("-plant nonsense exited %d, want the usage exit 2\n%s", res.code, res.stderr)
		}
	})
}

// TestTheCrashGoldens: each workload of gate/crash.json run whole, its root
// before and after as a golden: the two end states a kill may leave
// (cli.commands.7, A37), and the stages its boundaries fall in, written only
// with -update by a person who reads the diff. The kill test holds every
// killed root to these two. Risk: a command whose allowed ends move unseen.
func TestTheCrashGoldens(t *testing.T) {
	t.Parallel()
	for _, w := range workloads(t) {
		t.Run(w.Name, func(t *testing.T) {
			t.Parallel()
			whole := runWhole(t, w)
			if w.Seed == "waiting" && whole.before[lockFile] == whole.after[lockFile] {
				// the golden shows dashes for it, so it cannot say this
				t.Errorf("%s is the same before and after", lockFile)
			}
			var b strings.Builder
			fmt.Fprintf(&b, "$ gragas %s\n", strings.Join(w.Args, " "))
			for _, side := range []struct {
				name string
				snap map[string]string
			}{{"before", whole.before}, {"after", whole.after}} {
				fmt.Fprintf(&b, "--- %s\n", side.name)
				paths := make([]string, 0, len(side.snap))
				for p := range side.snap {
					paths = append(paths, p)
				}
				slices.Sort(paths)
				for _, p := range paths {
					sum := side.snap[p]
					if side.name == "after" && strings.HasPrefix(p, fixtureOut) {
						// a file the repository holds, which
						// TestFixtureWritesTheGoldensAndTheGateComparesThemWithoutWriting
						// compares byte for byte: its sum here would only make each
						// edit of the contract an edit of this golden
						sum = strings.Repeat("-", len(sum))
					}
					if strings.HasPrefix(p, "author/") || strings.HasPrefix(p, "plugins/") || p == proofGrid ||
						w.Seed == "waiting" && (p == lockFile || p == ".gragas/history.jsonl") {
						// the stand-in's bundle, its lock and its approval: the module is
						// built from this tree at test time, so its sum, and the sums of
						// the files that carry its digest, move with any change to the
						// stand-in or to what it imports. The proof grid's sum moves with
						// the stand-in's imports and the rule map too, code outside the
						// command, so a golden byte of it would go red on every change
						// there: TestTheProofGridsSumFollowsTheGridAlone holds it instead.
						// The path stays in the golden. The waiting seed's releases
						// ship the module, so its lock holds the digest, and its
						// history the digest of a plan that writes the lock.
						sum = strings.Repeat("-", len(sum))
					}
					fmt.Fprintf(&b, "%s %s\n", sum, p)
				}
			}
			fmt.Fprintf(&b, "--- boundaries\n%s\n", strings.Join(whole.stages, "\n"))
			goldenShown(t, "crash-"+w.Name, b.String())
		})
	}
}

// lockFile is the project's lock, by slash path in a root.
const lockFile = ".gragas/lock.json"

// fixtureOut is the folder the crash journey writes the fixture into.
const fixtureOut = "out/"

// proofGrid is the file prove --apply writes, by slash path in a root.
const proofGrid = "proof/grid.json"

// TestTheProofGridsSumFollowsTheGridAlone holds what the crash golden of
// prove no longer pins: the grid prove --apply writes in the crash child is a
// file of its own that the run made, the same bytes on two whole runs over
// one seed, and other bytes when a cell of the grid turns. Planted failure: a
// pair whose bad side the stand-in does not judge, which fails its cell and
// must move the sum. Risk: a grid that carries the moment or the root it was
// made in, or one blind to its cells.
func TestTheProofGridsSumFollowsTheGridAlone(t *testing.T) {
	t.Parallel()
	i := slices.IndexFunc(workloads(t), func(w workload) bool { return w.Command == "prove" })
	if i < 0 {
		t.Fatalf("%s holds no prove workload", crashListFile)
	}
	w := workloads(t)[i]
	first, second := runWhole(t, w), runWhole(t, w)
	sum, ok := first.after[proofGrid]
	if _, was := first.before[proofGrid]; was || !ok {
		t.Fatalf("the whole run did not make %s: before %t, after %t", proofGrid, was, ok)
	}
	if b, err := hex.DecodeString(sum); err != nil || len(b) != sha256.Size {
		t.Fatalf("%s sums to %q, not a SHA-256", proofGrid, sum)
	}
	if second.after[proofGrid] != sum {
		t.Errorf("two whole runs over one seed wrote two grids: %s and %s", sum, second.after[proofGrid])
	}
	planted := seeded(t, w)
	filestest.WriteFile(t, filepath.Join(planted.dir, "pairs", "go.errors.1", "1", "bad.txt"), []byte("fine too\n"))
	// A run that ends in error exits 1 too, so the failed proof it prints is
	// what tells the findings from it. The stand-in's rule is proposed, so the
	// finding says it is not proven.
	res := planted.runTo(t, nil, w.Args...)
	if res.code != 1 || !strings.Contains(strings.Join(strings.Fields(res.stdout), " "), "not proven: the rule is proposed") {
		t.Fatalf("prove over a pair the stand-in does not judge exited %d, want findings (1) naming the failed proof\n%s%s", res.code, res.stdout, res.stderr)
	}
	got, ok := planted.snapshot(t)[proofGrid]
	if !ok {
		t.Fatalf("prove ended on findings and wrote no %s\n%s%s", proofGrid, res.stdout, res.stderr)
	}
	if got == sum {
		t.Errorf("a grid with a failed cell sums as the passing one (%s): the sum is blind to the cells\n%s%s", got, res.stdout, res.stderr)
	}
}
