package journeys

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/confine"
	testenv "github.com/birdtable/go-testkit"
)

// The fixture journey proves the fixture rulebook with the real tool its
// bindings name, through the built binary. Its tested set is moved from the
// fixture's own (golangci-lint 2.1.0, adapter 1.0.0) to the one this tree
// carries and pins: golangci-lint 2.15.0 under the golangci-lint plugin 1.0.2.
// What it proves is the fixture copy at that set, never the fixture's own
// set, and every golden it holds is named prove-fixture-moved for that.
const (
	movedTool    = "golangci-lint"
	movedVersion = "2.15.0"
	movedAdapter = "1.0.2"
)

// recordingsEnv names the folder the release tier's real-tool variants write
// what they recorded and counted to; release-tier.yml sets it and prints the
// folder. Unset, those variants skip: the real tool runs on CI alone.
const recordingsEnv = "GRAGAS_TOOL_RECORDINGS"

// movedRecordings is the folder of the tool's runs recorded on CI for the
// moved fixture copy, which the pre-push journey replays.
func movedRecordings() string {
	return filepath.Join(moduleRoot(), "internal", "journeys", "testdata", "recorded", "fixture-moved-"+movedTool+"-"+movedVersion+"-adapter-"+movedAdapter)
}

// movedFixture is the base fixture with its tested set moved to the tool and
// adapter versions above; nothing else of it changes.
func movedFixture(t *testing.T) map[string]string {
	t.Helper()
	files := fixtureCopy(t, "base")
	book := files["rulebook.yaml"]
	for _, m := range [][2]string{
		{"- {name: golangci-lint, version: 2.1.0}", "- {name: golangci-lint, version: " + movedVersion + "}"},
		{"- {name: golangci-lint, version: 1.0.0}", "- {name: golangci-lint, version: " + movedAdapter + "}"},
	} {
		if strings.Count(book, m[0]) != 1 {
			t.Fatalf("the fixture's rulebook.yaml holds %q %d times, want once", m[0], strings.Count(book, m[0]))
		}
		book = strings.Replace(book, m[0], m[1], 1)
	}
	files["rulebook.yaml"] = book
	return files
}

// exeSuffix is the suffix a program's file carries on this system.
func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// installMoved adds the golangci-lint plugin this tree carries to the
// rulebook at dir and approves it by the digest tools.yaml pins.
func installMoved(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	key := movedTool + "@" + movedAdapter
	bundle := filepath.Join(t.TempDir(), movedTool, movedAdapter)
	copyTree(t, golangciBundle(movedAdapter), bundle)
	if r := run(t, dir, env, "plugin", "add", filepath.ToSlash(bundle), "--apply"); r.code != 0 {
		t.Fatalf("plugin add: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	if r := run(t, dir, env, "plugin", "approve", key, "--digest", toolsPin(t, key), "--apply"); r.code != 0 {
		t.Fatalf("plugin approve: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// toolAt points the settings file at program for the moved tool's version
// in the rulebook at dir, and hands back the settings as they were before.
func toolAt(t *testing.T, dir, settings, program string) []byte {
	t.Helper()
	physical, err := confine.Resolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	was, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	line := "tool-paths:\n  " + physical + ":\n    " + movedTool + "@" + movedVersion + ": " + program + "\n"
	if err := os.WriteFile(settings, append(slices.Clone(was), line...), 0o600); err != nil {
		t.Fatal(err)
	}
	return was
}

// fixtureRig is the moved fixture copy with the plugin approved and the
// tool's program the record and replay wrapper (testdata/toolrec), in mode.
type fixtureRig struct {
	dir      string
	env      map[string]string
	settings string
	without  []byte
	runs     string
	misses   string
}

// newFixtureRig makes the rig. In record mode the wrapper runs real and
// files each run in recordings; in replay mode it does again what recordings
// hold, and runs nothing.
func newFixtureRig(t *testing.T, mode, real, recordings string) *fixtureRig {
	t.Helper()
	g := &fixtureRig{dir: rulebookFrom(t, movedFixture(t)), env: ruleEnv(t)}
	g.env["COLUMNS"] = "80"
	g.settings = g.env["GRAGAS_CONFIG"]
	installMoved(t, g.dir, g.env)
	tools, err := confine.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	program := testenv.Build("./internal/journeys/testdata/toolrec").Install(t, tools, movedTool)
	notes := t.TempDir()
	g.runs, g.misses = filepath.Join(notes, "runs"), filepath.Join(notes, "misses")
	side := "mode " + mode + "\ndir " + recordings + "\nruns " + g.runs + "\nmisses " + g.misses + "\n"
	if real != "" {
		side += "real " + real + "\n"
	}
	if err := os.WriteFile(strings.TrimSuffix(program, filepath.Ext(program))+".toolrec", []byte(side), 0o600); err != nil {
		t.Fatal(err)
	}
	g.without = toolAt(t, g.dir, g.settings, program)
	return g
}

// ran is how many times the tool's program was run.
func (g *fixtureRig) ran(t *testing.T) int {
	t.Helper()
	b, err := os.ReadFile(g.runs)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// missed is why a replayed run had no recording, "" when none missed.
func (g *fixtureRig) missed(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(g.misses)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// fixtureJourney runs the journey's steps on g, handing see each step's
// name, its arguments and what it gave; the grid after the first proof is
// handed as the step "grid", with no arguments and the file as its stdout.
// The steps: prove; explain the rule whose pair is broken next; put the bad
// side over the good one and prove again; put it back and prove again; prove
// once more, which runs no tool; take the tool's program away and prove every
// case again, so its column is not run.
func fixtureJourney(t *testing.T, g *fixtureRig, see func(step string, args []string, r result)) {
	t.Helper()
	do := func(step string, args ...string) {
		see(step, args, run(t, g.dir, g.env, args...))
	}
	do("proved", "prove", "--apply")
	see("grid", nil, result{stdout: gridAt(t, g.dir)})
	do("proved-explain", "explain", "go.errors.1")
	pair := filepath.Join(g.dir, "pairs", "go.errors.1", "1")
	good, err := os.ReadFile(filepath.Join(pair, "good.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	bad, err := os.ReadFile(filepath.Join(pair, "bad.go.txt"))
	if err != nil {
		t.Fatal(err)
	}
	write := func(b []byte) {
		if err := os.WriteFile(filepath.Join(pair, "good.go.txt"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(bad)
	do("broken", "prove", "--apply")
	do("broken-explain", "explain", "go.errors.1")
	write(good)
	do("fixed", "prove", "--apply")
	do("fixed-explain", "explain", "go.errors.1")
	before := g.ran(t)
	do("again", "prove", "--apply")
	if n := g.ran(t) - before; n != 0 {
		t.Errorf("a second run with nothing changed ran the tool %d times", n)
	}
	if err := os.WriteFile(g.settings, g.without, 0o600); err != nil {
		t.Fatal(err)
	}
	do("removed", "prove", "--rerun", "--apply")
	do("removed-show", "prove", "--show")
}

// TestProveTheFixtureMovedTo2150EnforcesBreaksAndReturns: the fixture copy
// whose tested set is moved to golangci-lint 2.15.0 and its plugin 1.0.2,
// proven through the built binary with the tool's runs replayed from what
// the release tier recorded with the real tool (testdata/recorded). Each
// step is a golden, and so is the grid the first proof writes: it is the
// grid of the moved copy, not of the fixture's own 2.1.0 set, which
// contract/fixture/grid.json holds by hand. No replayed run may miss its
// recording, and the run after the fix runs no tool. Risk: a standing that
// stays enforced over a broken pair, or does not come back when it is fixed;
// a grid that runs the tool again when nothing changed; a tool gone that
// leaves its cells claiming a pass.
func TestProveTheFixtureMovedTo2150EnforcesBreaksAndReturns(t *testing.T) {
	t.Parallel()
	g := newFixtureRig(t, "replay", "", movedRecordings())
	fixtureJourney(t, g, func(step string, args []string, r result) {
		if args == nil {
			uitest.Golden(t, "prove-fixture-moved-"+step, r.stdout)
			return
		}
		uitest.Golden(t, "prove-fixture-moved-"+step+"-80", recordMasked(args, r))
	})
	if m := g.missed(t); m != "" {
		t.Errorf("a replayed run had no recording; record again in the release tier:\n%s", m)
	}
}

// TestProveTheFixtureMovedTo2150WithTheRealToolReplaysAsRecorded: the
// release tier's variant. The same steps run with the real golangci-lint
// 2.15.0 this tree installs (.tools/bin), each run of it recorded, then run
// again over a fresh copy replaying those recordings; every step must say
// the same both times and no replayed run may miss. The recordings are
// written below the folder recordingsEnv names, which release-tier.yml prints
// for them to be committed as testdata/recorded. Risk: recordings that hold
// this machine (a path, a time) or miss a run, so the pre-push journey
// proves something the real tool never said.
func TestProveTheFixtureMovedTo2150WithTheRealToolReplaysAsRecorded(t *testing.T) {
	t.Parallel()
	out := realToolsFolder(t)
	recordings := filepath.Join(out, filepath.Base(movedRecordings()))
	real := filepath.Join(moduleRoot(), ".tools", "bin", movedTool+exeSuffix())
	said := map[string]string{}
	rec := newFixtureRig(t, "record", real, recordings)
	var order []string
	fixtureJourney(t, rec, func(step string, args []string, r result) {
		said[step] = recordMasked(args, r)
		order = append(order, step)
	})
	var log strings.Builder
	for _, step := range order {
		fmt.Fprintf(&log, "=== %s\n%s\n", step, said[step])
	}
	writeOut(t, out, "fixture-moved-transcripts.txt", log.String())
	t.Log(log.String())
	rep := newFixtureRig(t, "replay", "", recordings)
	fixtureJourney(t, rep, func(step string, args []string, r result) {
		if got := recordMasked(args, r); got != said[step] {
			t.Errorf("%s: the replay says\n%s\nthe real tool said\n%s", step, got, said[step])
		}
	})
	if m := rep.missed(t); m != "" {
		t.Errorf("a replayed run had no recording:\n%s", m)
	}
}

// TestProveTheMigratedCopyOfTheOwnersRulebookCountsItsStandings: the
// release tier's variant over the owner's rulebook, migrated into a temp
// folder (never committed) and proven with the real golangci-lint. It prints
// how many rules stand enforced and planned, and how many cells are a pass,
// unproven (a fail) and not run, with no golden: the numbers move with the
// owner's content. The counts are written below the folder recordingsEnv
// names, which release-tier.yml prints. Risk: a migrated book prove cannot
// run, or whose counts no run reports.
func TestProveTheMigratedCopyOfTheOwnersRulebookCountsItsStandings(t *testing.T) {
	t.Parallel()
	out := realToolsFolder(t)
	dir := newFolder(t)
	copyTree(t, oldBook(), dir)
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	env["GRAGAS_NAMES_FILE"] = ""
	if r := run(t, dir, env, append(append([]string{"migrate"}, migrateFlags()...), "--apply")...); r.code != 0 {
		t.Fatalf("migrate --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	installMoved(t, dir, env)
	toolAt(t, dir, env["GRAGAS_CONFIG"], filepath.Join(moduleRoot(), ".tools", "bin", movedTool+exeSuffix()))
	proved := run(t, dir, env, "prove", "--apply")
	cover := run(t, dir, env, "coverage", "--json")
	shown := run(t, dir, env, "prove", "--show", "--json")
	var c struct {
		Data struct {
			Rules []struct{ Standing string }
		}
	}
	var s struct {
		Data struct {
			Cells []struct{ Result string }
		}
	}
	cerr, serr := json.Unmarshal([]byte(cover.stdout), &c), json.Unmarshal([]byte(shown.stdout), &s)
	standings, results := map[string]int{}, map[string]int{}
	for _, r := range c.Data.Rules {
		standings[r.Standing]++
	}
	for _, x := range s.Data.Cells {
		results[x.Result]++
	}
	summary := fmt.Sprintf("the migrated copy: prove exit %d; %d rules, %d enforced, %d planned; %d cells, %d pass, %d unproven (fail), %d not run\nstandings %v\nresults %v\n",
		proved.code, len(c.Data.Rules), standings["enforced"], standings["planned"], len(s.Data.Cells), results["pass"], results["fail"], results["not run"], standings, results)
	writeOut(t, out, "migrated-counts.txt", summary+"\n"+transcript([]string{"prove", "--apply"}, proved))
	t.Log(summary)
	if cerr != nil || serr != nil || len(s.Data.Cells) == 0 {
		t.Errorf("no counts: coverage %v, show %v\n%s\n%s%s\n%s%s", cerr, serr, transcript([]string{"prove", "--apply"}, proved), cover.stdout, cover.stderr, shown.stdout, shown.stderr)
	}
}

// realToolsFolder is the folder recordingsEnv names, made if need be; the
// test is skipped, saying why, when it names none.
func realToolsFolder(t *testing.T) string {
	t.Helper()
	out := os.Getenv(recordingsEnv)
	if out == "" {
		t.Skip(recordingsEnv + " is not set: release-tier.yml sets it, and the real tool runs on CI alone")
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		t.Fatal(err)
	}
	return out
}

// writeOut writes body to name in out.
func writeOut(t *testing.T, out, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(out, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
