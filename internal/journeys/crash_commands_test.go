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
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	"github.com/birdtable/go-console/uitest"
	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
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

// A workload is one row of the crash list that is crash-injected.
type workload struct {
	Command string   `json:"command"`
	Covers  []string `json:"covers"`
	Seed    string   `json:"seed"`
	// Root is the folder, from the seed's root, the command changes and keeps
	// its journal for, "" for the seed's root itself.
	Root   string   `json:"root"`
	Args   []string `json:"args"`
	Points int      `json:"points"`
}

// name is what the workload's subtests and its golden are called: the one
// command it covers, its words joined by a dash, or its family when it stands
// for more than one, since a family may have a workload for each command.
func (w workload) name() string {
	if len(w.Covers) == 1 {
		return strings.ReplaceAll(w.Covers[0], " ", "-")
	}
	return w.Command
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
	names := map[string]bool{}
	for _, w := range out {
		if w.Points < minPoints {
			t.Fatalf("%s: %s kills at %d points, fewer than one in each of the %d stages", crashListFile, w.name(), w.Points, minPoints)
		}
		if names[w.name()] {
			t.Fatalf("%s: two workloads are called %s, so one golden would hold both", crashListFile, w.name())
		}
		names[w.name()] = true
	}
	if len(out) == 0 {
		t.Fatalf("%s holds no workload, so no command is killed", crashListFile)
	}
	return out
}

// A commandRoot is one run's folders: the root the command works in, its
// environment, and the state folder its lock and journal live in.
type commandRoot struct {
	dir, state string
	env        map[string]string
	// at is the workload's Root: the folder of dir the change's own run is
	// journalled for, "" for dir. A run of dir's own journal may come before
	// it, so the checker reads both.
	at string
	// tags are the tags the child's one commit carries (gragas-crash run
	// -tag): the child starts no git, so a git tag in the root is not read.
	tags []string
	// releases is the folder, from the root, the child reads every rulebook
	// source from (gragas-crash run -releases), "" for none.
	releases string
	// clock is the child's clock in Unix seconds (gragas-crash run -at), "" for
	// the one it keeps.
	clock string
	// judged is whether the last recovery's check found a run in the
	// journal to judge.
	judged bool
}

// seeded is a root of w's seed with an environment of its own: the account's
// git identity, the settings naming git, and fresh state and cache folders.
func seeded(t *testing.T, w workload) *commandRoot {
	t.Helper()
	var dir string
	switch w.Seed {
	case "empty":
		dir = newFolder(t)
	case "tables":
		// init makes the tables, in the crash child below
		dir = newFolder(t)
	case "tables-by-hand":
		dir = newFolder(t)
	case "tagged":
		dir = historyRepo(t, "")
	case "unwritten":
		dir = boundRepo(t)
	case "proved":
		dir = promoteRepo(t)
	case "project":
		// a project that pins the check journeys' book from a folder, with
		// no waivers or baselines file yet: waive adds the first waiver and
		// baseline records the first baseline
		dir = projectRepo(t, "gate")
	case "behind":
		dir = behindRepo(t)
	case "stale":
		// a folder the fixture was written into before, with one document
		// that is not this engine's: that one is replaced, the rest made
		dir = newFolder(t)
		put(t, dir, map[string]string{"out/bundle.json": "{}\n"})
	case "authored", "added":
		// a rulebook with a plugin's author folder in it, not added yet
		dir = promoteRepo(t)
		put(t, filepath.Join(dir, authored, "1.0.0"), bundleOf(t, "lint-a", "1.0.0"))
	default:
		t.Fatalf("%s: the seed %q is none the journey knows", w.name(), w.Seed)
	}
	env := ruleEnv(t)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", ""
	root := &commandRoot{dir: dir, state: appFolders(t, env).State, env: env, at: w.Root}
	if w.Seed == "behind" {
		root.releases = "releases"
	}
	if w.Seed == "tables" {
		if r := root.runTo(t, nil, append(append([]string{"init"}, initFlags()...), "--part", "go", "--apply")...); r.code != 0 {
			t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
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
		for _, name := range []string{"rulebook.jsonl", "tags.jsonl"} {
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
	if w.Seed == "added" {
		// the plugin added in the crash child, so each root holds the same
		// history, and then the author's next version beside the one added
		if r := root.runTo(t, nil, "plugin", "add", authored+"/1.0.0", "--apply"); r.code != 0 {
			t.Fatalf("plugin add: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		put(t, filepath.Join(dir, authored, "1.1.0"), bundleOf(t, "lint-a", "1.1.0"))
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

// authored is the author's folder of the plugin the seeds authored and added
// hold, from the root, with a folder in it for each version.
const authored = "author/lint-a"

// behindRepo is a project whose pin and lock are at release 0.9.0 of the
// parent stand-in, with a waiver of the rule release 1.0.0 retires. The
// pin names a URL, the same in every root, and the crash child answers it from
// the folder releases.
func behindRepo(t *testing.T) string {
	t.Helper()
	old := parentBundle(t)
	dir := t.TempDir()
	files := map[string]string{".git": "gitdir: elsewhere\n", ".gragas/waivers.json": waiverOf("std.errors.3")}
	for v, bundle := range map[string]string{"0.9.0": old, "1.0.0": nextBundle(t, old)} {
		files["releases/"+v+"/bundle.json"] = bundle
		files["releases/"+v+".tag"] = "release fixture-parent " + v + "\n\nfingerprint: " + fingerprintOf(t, map[string]string{"bundle.json": bundle}) + "\n"
	}
	put(t, dir, files)
	upgradePin(t, dir, "https://rules.example.test/parent.git", "0.9.0", fingerprintOf(t, map[string]string{"bundle.json": old}))
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	return dir
}

// byHand rewrites the first line of the table file at path as a person would,
// with a space the canonical form has not.
func byHand(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, path, []byte(strings.Replace(string(data), `{"`, `{ "`, 1)))
}

// boundRepo is the promote book with go.errors.2 active and bound to
// golangci-lint's errorlint, written by hand into its rules file.
func boundRepo(t *testing.T) string {
	t.Helper()
	dir := promoteRepo(t)
	const may = "    strength: may\n    status: proposed\n    origin: authored\n    sources:\n      - ref: effective-go\n        backs: rule\n"
	bound := "    strength: may\n    status: active\n    origin: authored\n    sources:\n      - ref: effective-go\n        backs: rule\n" +
		"    bindings:\n      - tool: golangci-lint\n        target: source\n        key: errorlint\n        value: true\n        severity: error\n        rung: 1\n        run_point: commit\n"
	rules := strings.Replace(promoteRules, may, bound, 1)
	if rules == promoteRules {
		t.Fatal("the fixture's may rule was not bound")
	}
	filestest.WriteFile(t, filepath.Join(dir, "language", "go", "rules", "errors.yaml"), []byte(rules))
	return dir
}

// child is the crash child's binary over this root: it starts in the root,
// in the isolated environment with this root's variables on top.
func (r *commandRoot) child() *testenv.Binary { return r.childIn("") }

// childIn is child started in folder, a folder of the root by its slash path.
func (r *commandRoot) childIn(folder string) *testenv.Binary {
	// The env as the system the child is built for reads it (placed): on Windows,
	// where appdirs reads only LOCALAPPDATA and USERPROFILE, a raw env would put
	// every child's lock and journal in one shared folder.
	env := placed(r.env)
	kv := make([]string, 0, len(env))
	for _, k := range slices.Sorted(maps.Keys(env)) {
		kv = append(kv, k+"="+env[k])
	}
	return testenv.Build("cmd/gragas-crash").Dir(filepath.Join(r.dir, filepath.FromSlash(folder))).Env(kv...)
}

// folders are the folders of the root whose journals a run of the workload
// writes: the root, and the workload's own when it has one.
func (r *commandRoot) folders() []string {
	if r.at == "" {
		return []string{""}
	}
	return []string{"", r.at}
}

// in says which of the root's folders a finding is about, "" for the root.
func in(folder string) string {
	if folder == "" {
		return ""
	}
	return " in " + folder
}

// run is the child's run mode with the root's tags, releases and clock.
func (r *commandRoot) run() []string {
	out := []string{"run"}
	for _, n := range r.tags {
		out = append(out, "-tag", n)
	}
	if r.releases != "" {
		out = append(out, "-releases", r.releases)
	}
	if r.clock != "" {
		out = append(out, "-at", r.clock)
	}
	return out
}

// runTo runs the command line to its end in the child, with the run mode's
// flags before --.
func (r *commandRoot) runTo(t *testing.T, flags []string, line ...string) result {
	t.Helper()
	return r.runIn(t, "", flags, line...)
}

// runIn is runTo with the child started in a folder of the root.
func (r *commandRoot) runIn(t *testing.T, folder string, flags []string, line ...string) result {
	t.Helper()
	res := r.childIn(folder).Run(append(append(append(r.run(), flags...), "--"), line...)...)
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
	err := filepath.WalkDir(r.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		rel, err := filepath.Rel(r.dir, p)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		sum := sha256.Sum256(data)
		out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// hasJournal is whether any root's file journal, its .files/journal, is under
// the root's state folder.
func (r *commandRoot) hasJournal(t *testing.T) bool {
	t.Helper()
	found := false
	err := filepath.WalkDir(r.state, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil && !d.IsDir() && d.Name() == "journal" && strings.HasSuffix(filepath.Dir(p), ".files") {
			found = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// listed is each run of the journal of a folder of the root and its state,
// open or the outcome its close records, as journal list --json reads them through the
// Journal port, run in the child over this root as cmd/gragas runs it. The
// checker never reads the fields of a line, so a form of the line that moves
// cannot blind it, and a journal the port refuses fails the test.
func (r *commandRoot) listed(t *testing.T, folder string) map[string]string {
	t.Helper()
	res := r.runIn(t, folder, nil, "journal", "list", "--json")
	var l struct {
		Runs []struct {
			Run   string `json:"run"`
			State string `json:"state"`
		} `json:"runs"`
	}
	if res.code != 0 {
		t.Fatalf("journal list --json%s exited %d: the journal could not be read through the port\n%s%s", in(folder), res.code, res.stdout, res.stderr)
	}
	if err := json.Unmarshal([]byte(res.stdout), &l); err != nil {
		t.Fatalf("journal list --json printed %q, not a listing: %v", res.stdout, err)
	}
	out := map[string]string{}
	for _, run := range l.Runs {
		if run.Run == "" || run.State == "" {
			t.Fatalf("journal list --json listed %+v, not a run and its state", run)
		}
		out[run.Run] = run.State
	}
	return out
}

// openRuns is the runs the journals of the root's folders hold with no
// close, by folder; a folder with none is not in it.
func (r *commandRoot) openRuns(t *testing.T) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, folder := range r.folders() {
		for run, state := range r.listed(t, folder) {
			if state == "open" {
				out[folder] = append(out[folder], run)
			}
		}
		slices.Sort(out[folder])
	}
	maps.DeleteFunc(out, func(_ string, runs []string) bool { return len(runs) == 0 })
	return out
}

// count is how many runs open holds over every folder.
func count(open map[string][]string) int {
	n := 0
	for _, runs := range open {
		n += len(runs)
	}
	return n
}

// whole is one workload run whole in a fresh root: the root before, the
// root after, and the stage of each boundary it numbered.
type whole struct {
	before, after map[string]string
	stages        []string
}

// changed is how many files the command made, changed or removed.
func (w whole) changed() int {
	n := 0
	for p, sum := range w.after {
		if w.before[p] != sum {
			n++
		}
	}
	for p := range w.before {
		if _, ok := w.after[p]; !ok {
			n++
		}
	}
	return n
}

func runWhole(t *testing.T, w workload) whole {
	t.Helper()
	r := seeded(t, w)
	before := r.snapshot(t)
	res := r.runTo(t, nil, w.Args...)
	if res.code != 0 {
		t.Fatalf("%s: the whole run exited %d\n%s%s", w.name(), res.code, res.stdout, res.stderr)
	}
	out := whole{before: before, after: r.snapshot(t), stages: boundariesOf(t, res)}
	if len(out.stages) == 0 || sameFiles(out.before, out.after) {
		t.Fatalf("%s: the whole run numbered %d boundaries and changed the root %t: it proves nothing", w.name(), len(out.stages), !sameFiles(out.before, out.after))
	}
	if open := r.openRuns(t); len(open) > 0 {
		t.Fatalf("%s: the whole run left %v open", w.name(), open)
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

// killPoints draws the boundaries to kill at from seed: points of them,
// taking each stage in turn so every stage that has boundaries is hit, or
// every boundary when all is set.
func killPoints(seed uint64, stages []string, points int, all bool) []int {
	by := map[string][]int{}
	var order []string
	for at, s := range stages {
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
	for _, s := range order {
		r.Shuffle(len(by[s]), func(i, j int) { by[s][i], by[s][j] = by[s][j], by[s][i] })
	}
	var out []int
	for len(out) < points {
		took := false
		for _, s := range order {
			if len(out) < points && len(by[s]) > 0 {
				out, by[s], took = append(out, by[s][0]), by[s][1:], true
			}
		}
		if !took {
			break
		}
	}
	slices.Sort(out)
	return out
}

// TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfter is the crash
// injection of each workload of gate/crash.json: killed with SIGKILL at
// boundaries drawn from a seed over its stages (at least its points, every
// boundary under task crash), then recovered by journal recover --apply,
// the root is the root before the command or after a whole run of it, the
// recovery ends done (so the kill left no lock held), and no run is open. A
// failure names the seed and the boundary. Risk: a writing command that
// leaves a root half written, or a run open, when it dies between two of
// its effects.
func TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfter(t *testing.T) {
	t.Parallel()
	seed, count := crashSettings(t)
	all := count > shortPoints
	for _, w := range workloads(t) {
		t.Run(w.name(), func(t *testing.T) {
			t.Parallel()
			whole := runWhole(t, w)
			at := killPoints(seed, whole.stages, w.Points, all)
			if len(at) < w.Points {
				t.Fatalf("%s numbers %d boundaries, fewer than its %d points", w.name(), len(whole.stages), w.Points)
			}
			for _, s := range []string{"before-intent", "after-intent", "between-files", "after-record"} {
				// a run that writes no record (preset) has no boundary after one
				if !slices.Contains(whole.stages, s) {
					continue
				}
				if !slices.ContainsFunc(at, func(n int) bool { return whole.stages[n] == s }) {
					t.Errorf("seed %d: no kill point of %s falls %s", seed, w.name(), s)
				}
			}
			t.Logf("crash %s: seed %d, boundaries %v of %d (%s=%d runs them again)", w.name(), seed, at, len(whole.stages), seedVar, seed)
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
			t.Logf("crash %s: killed at %d boundaries, %d with a run to judge, %d proved", w.name(), len(at), j, p)
			if p == 0 {
				t.Errorf("seed %d: %s was killed at %d boundaries and none left a run in the journal that the checker proved", seed, w.name(), len(at))
			}
		})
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
// ends it busy), and the root is before or after with no run open. A
// workload that changes a folder of the root keeps that change's run in the
// folder's journal, so the runs of both are counted and both are recovered.
func recovered(t *testing.T, r *commandRoot, w whole, stage string) []string {
	t.Helper()
	var bad []string
	if stage != "before-intent" && !r.hasJournal(t) {
		// the child's journal is not where the root reads it: openRuns would read an empty folder
		bad = append(bad, "killed "+stage+", no journal is under the root's state folder "+r.state)
	}
	held := r.openRuns(t)
	switch {
	case stage == "before-intent" && count(held) != 0:
		bad = append(bad, fmt.Sprintf("killed before the intent, the journal holds %v open", held))
	case (stage == "after-intent" || stage == "between-files") && count(held) != 1:
		bad = append(bad, fmt.Sprintf("killed %s, the journal holds %v open, want the one run journal recover rolls back", stage, held))
	case stage == "after-record" && count(held) > 1:
		bad = append(bad, fmt.Sprintf("killed after the record, the journal holds %v open, want the run or none", held))
	}
	for _, folder := range slices.Sorted(maps.Keys(held)) {
		bad = append(bad, r.readRefused(t, folder, stage, held[folder])...)
	}
	for _, folder := range r.folders() {
		if rec := r.runIn(t, folder, nil, "journal", "recover", "--apply"); rec.code != 0 {
			bad = append(bad, fmt.Sprintf("journal recover --apply exited %d after the kill%s (a lock still held ends it busy)\n%s%s", rec.code, in(folder), rec.stdout, rec.stderr))
		}
	}
	for _, folder := range slices.Sorted(maps.Keys(held)) {
		read := r.runIn(t, folder, nil, reader)
		said := read.stdout + read.stderr
		// a root put back before init or migrate, and a folder that is no
		// rulebook's, hold none to read: the reader refuses (exit 5) saying so,
		// and names no open run
		noBook := read.code == 5 && strings.Contains(said, "no rulebook.yaml here") && !strings.Contains(said, "journal recover")
		// a root put back before validate --apply holds its lines written by
		// hand again: the reader reads it and ends on findings (exit 1)
		byHandStill := read.code == 1 && strings.Contains(said, "edited by hand")
		if read.code != 0 && !noBook && !byHandStill {
			bad = append(bad, fmt.Sprintf("killed %s and recovered, gragas %s%s exited %d, want it read\n%s", stage, reader, in(folder), read.code, said))
		}
	}
	if end := endState(r.snapshot(t), w); end != "before" && end != "after" {
		bad = append(bad, "after the kill and the recovery the root is neither before nor after the command: "+end)
	}
	r.judged = false
	for _, folder := range r.folders() {
		after := r.listed(t, folder)
		r.judged = r.judged || len(after) > 0
		for _, run := range slices.Sorted(maps.Keys(after)) {
			if after[run] == "open" {
				bad = append(bad, fmt.Sprintf("after the recovery run %s%s is open", run, in(folder)))
			}
		}
	}
	if !r.judged && stage != "before-intent" {
		// killed past the intent, the run was journalled: a journal that lists
		// no run is a checker with no run to judge, and red
		bad = append(bad, "killed "+stage+", the journal lists no run after the recovery: the checker has no run to judge")
	}
	return bad
}

// reader is the reading command a killed root is read with, before and
// after its recovery: validate reads the rulebook and its history file, which
// every writing command's run may have left half written.
const reader = "validate"

// readRefused is what is wrong with a reading command in a folder of the root whose
// journal holds the runs held open, none when it holds, and reads nothing
// (A37, architecture 5.2). Killed, the run left no lock held: it was
// interrupted, and the reader ends not ready (exit 4), naming the first run
// and journal recover. Stopped with its lock still held (stage "held"), the
// run is writing now, and the reader ends busy (exit 3) and names no
// recovery.
func (r *commandRoot) readRefused(t *testing.T, folder, stage string, held []string) []string {
	t.Helper()
	read := r.runIn(t, folder, nil, reader)
	said := read.stdout + read.stderr
	code, word, next, want := 4, "not ready", "gragas journal recover --apply", "not ready naming the run and journal recover"
	if stage == "held" {
		code, word, next, want = 3, "busy", "wait for the other run to end", "busy naming the run, and to wait"
	}
	if read.code == code && strings.Contains(said, word) && strings.Contains(said, held[0]) && strings.Contains(said, next) {
		return nil
	}
	return []string{fmt.Sprintf("%s with %v open, gragas %s%s exited %d; want %s\n%s", stage, held, reader, in(folder), read.code, want, said)}
}

// checkRecovered fails the test with what recovered finds.
func checkRecovered(t *testing.T, r *commandRoot, w whole, stage string) {
	t.Helper()
	if bad := recovered(t, r, w, stage); len(bad) > 0 {
		t.Error(strings.Join(bad, "\n"))
	}
}

// TestTheCommandCrashCheckerGoesRedOnItsPlants: the checker, recovered, is
// held to planted failures, each beside a control
// that passes it (gates.plants.1). Planted on every workload
// that changes more than one file, since one file written whole is the root
// after and no half: a write path that
// writes its first file before it journals anything of the run, its intent first
// (store.consistency.4), so recovery has nothing to roll back; the control is
// the kills of TestEveryWritingCommandKilledAtABoundaryIsBeforeOrAfter. Planted
// on the first workload: a lock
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
	for _, w := range workloads(t) {
		t.Run("a write before the intent of "+w.name(), func(t *testing.T) {
			t.Parallel()
			whole := runWhole(t, w)
			if whole.changed() < 2 {
				return
			}
			planted := seeded(t, w)
			planted.killAt(t, -1, "", "intent-late", w.Args...)
			bad := recovered(t, planted, whole, "planted")
			if !slices.ContainsFunc(bad, func(b string) bool { return strings.Contains(b, "neither before nor after the command") }) {
				t.Errorf("the planted write before the intent left a root the checker does not call half written: %q", bad)
			}
		})
	}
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
		t.Run(w.name(), func(t *testing.T) {
			t.Parallel()
			whole := runWhole(t, w)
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
					if strings.HasPrefix(p, "author/") || strings.HasPrefix(p, "plugins/") || p == proofGrid {
						// the stand-in's bundle, its lock and its approval: the module is
						// built from this tree at test time, so its sum, and the sums of
						// the files that carry its digest, move with any change to the
						// stand-in or to what it imports. The proof grid's sum moves with
						// the stand-in's imports and the rule map too, code outside the
						// command, so a golden byte of it would go red on every change
						// there: TestTheProofGridsSumFollowsTheGridAlone holds it instead.
						// The path stays in the golden.
						sum = strings.Repeat("-", len(sum))
					}
					fmt.Fprintf(&b, "%s %s\n", sum, p)
				}
			}
			fmt.Fprintf(&b, "--- boundaries\n%s\n", strings.Join(whole.stages, "\n"))
			uitest.Golden(t, "crash-"+w.name(), b.String())
		})
	}
}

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
	// what tells the findings from it.
	res := planted.runTo(t, nil, w.Args...)
	if res.code != 1 || !strings.Contains(res.stdout, "proof failing") {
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
