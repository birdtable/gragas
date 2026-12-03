package journeys

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

// recordingsEnv names the folder the release tier records the real tool's
// runs into; release-tier.yml sets it, and prints the folder for the
// recordings to be committed below testdata/recorded. Unset, as on every
// other run, the journeys replay the committed recordings and no tool runs.
const recordingsEnv = "GRAGAS_TOOL_RECORDINGS"

// movedRecorded is the folder below testdata/recorded of the tool's runs
// over the moved fixture copy.
const movedRecorded = "fixture-moved-" + movedTool + "-" + movedVersion + "-adapter-" + movedAdapter

// recordedAt is the folder of the tool's runs named name, and whether this
// run records them: below the folder recordingsEnv names, recorded afresh
// with the real tool, or else the committed one, replayed.
func recordedAt(t *testing.T, name string) (string, bool) {
	t.Helper()
	if out := os.Getenv(recordingsEnv); out != "" {
		dir := filepath.Join(out, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return dir, true
	}
	return filepath.Join(moduleRoot(), "internal", "journeys", "testdata", "recorded", name), false
}

// realTool is the golangci-lint task tools installs in .tools/bin, by the
// name the system gives a program.
func realTool(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath(filepath.Join(moduleRoot(), ".tools", "bin", movedTool))
	if err != nil {
		t.Fatalf("recording needs the real %s that task tools installs: %v", movedTool, err)
	}
	return p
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

// wrapper is the record and replay program (testdata/toolrec) installed as
// the tool, with the files it notes each run and each miss in.
type wrapper struct {
	program, runs, misses string
}

// newWrapper installs the wrapper in mode. In record mode it runs real and
// files each run in recordings; in replay mode it does again what recordings
// hold, and runs nothing.
func newWrapper(t *testing.T, mode, real, recordings string) wrapper {
	t.Helper()
	tools, err := confine.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	notes := t.TempDir()
	w := wrapper{program: testenv.Build("./internal/journeys/testdata/toolrec").Install(t, tools, movedTool),
		runs: filepath.Join(notes, "runs"), misses: filepath.Join(notes, "misses")}
	side := "mode " + mode + "\ndir " + recordings + "\nruns " + w.runs + "\nmisses " + w.misses + "\n"
	if real != "" {
		side += "real " + real + "\n"
	}
	if err := os.WriteFile(strings.TrimSuffix(w.program, filepath.Ext(w.program))+".toolrec", []byte(side), 0o600); err != nil {
		t.Fatal(err)
	}
	return w
}

// ran is how many times the tool's program was run.
func (w wrapper) ran(t *testing.T) int {
	t.Helper()
	b, err := os.ReadFile(w.runs)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// missed is why a replayed run had no recording, "" when none missed.
func (w wrapper) missed(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(w.misses)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// fixtureRig is the moved fixture copy with the plugin approved and the
// tool's program the wrapper; without is the settings with no tool path.
type fixtureRig struct {
	wrapper
	dir, settings string
	env           map[string]string
	without       []byte
}

// newFixtureRig makes the rig with the wrapper in mode.
func newFixtureRig(t *testing.T, mode, real, recordings string) *fixtureRig {
	t.Helper()
	g := &fixtureRig{dir: rulebookFrom(t, movedFixture(t)), env: ruleEnv(t)}
	g.env["COLUMNS"] = "80"
	g.settings = g.env["GRAGAS_CONFIG"]
	installMoved(t, g.dir, g.env)
	g.wrapper = newWrapper(t, mode, real, recordings)
	g.without = toolAt(t, g.dir, g.settings, g.program)
	return g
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

// masked is a step as its golden holds it: the grid with its digests and run
// ids masked, any other step as recordMasked writes it.
func masked(args []string, r result) string {
	if args == nil {
		return recordRun.ReplaceAllString(recordDigest.ReplaceAllString(r.stdout, "sha256:<digest>"), "run${1}<id>")
	}
	return recordMasked(args, r)
}

// TestProveTheFixtureMovedTo2150EnforcesBreaksAndReturns: the fixture copy
// whose tested set is moved to golangci-lint 2.15.0 and its plugin 1.0.2,
// proven through the built binary with the tool's runs replayed from what
// the release tier recorded with the real tool (testdata/recorded). Each
// step is a golden, and so is the grid the first proof writes: it is the
// grid of the moved copy, not of the fixture's own 2.1.0 set, which
// contract/fixture/grid.json holds by hand. No replayed run may miss its
// recording, and the run after the fix runs no tool. Where recordingsEnv
// names a folder (the release tier), the steps first run with the real tool,
// recording it there, and the replay must then say what the real tool said.
// Risk: a standing that stays enforced over a broken pair, or does not come
// back when it is fixed; a grid that runs the tool again when nothing
// changed; a tool gone that leaves its cells claiming a pass; recordings
// that hold the machine they were made on, so a replay says what the real
// tool never did.
func TestProveTheFixtureMovedTo2150EnforcesBreaksAndReturns(t *testing.T) {
	t.Parallel()
	recordings, record := recordedAt(t, movedRecorded)
	said := map[string]string{}
	if record {
		rec := newFixtureRig(t, "record", realTool(t), recordings)
		var log strings.Builder
		fixtureJourney(t, rec, func(step string, args []string, r result) {
			said[step] = masked(args, r)
			fmt.Fprintf(&log, "=== %s\n%s\n", step, said[step])
		})
		writeOut(t, filepath.Dir(recordings), movedRecorded+".txt", log.String())
		machineFree(t, recordings)
	}
	g := newFixtureRig(t, "replay", "", recordings)
	fixtureJourney(t, g, func(step string, args []string, r result) {
		got := masked(args, r)
		if record && got != said[step] {
			t.Errorf("%s: the replay says\n%s\nthe real tool said\n%s", step, got, said[step])
		}
		if args == nil {
			uitest.Golden(t, "prove-fixture-moved-"+step, got)
			return
		}
		uitest.Golden(t, "prove-fixture-moved-"+step+"-80", got)
	})
	if m := g.missed(t); m != "" {
		t.Errorf("a replayed run had no recording; the release tier records them again:\n%s", m)
	}
}

// TestProveTheMigratedCopyOfTheOwnersRulebookCountsItsStandings: the owner's
// rulebook, migrated into a temp folder (never committed) and proven. Where
// recordingsEnv names a folder (the release tier) it is proven with the real
// golangci-lint 2.15.0, and nothing of the tool's runs is kept: only the counts
// are written there. Everywhere else no tool path is set, so no tool runs and
// every cell is not run. It logs how many rules stand enforced and planned,
// and how many cells are a pass, unproven (a fail) and not run, with no
// golden: the numbers move with the owner's content. Risk: a migrated book
// prove cannot run, or whose counts no run reports.
func TestProveTheMigratedCopyOfTheOwnersRulebookCountsItsStandings(t *testing.T) {
	t.Parallel()
	out := os.Getenv(recordingsEnv)
	dir := newFolder(t)
	copyTree(t, oldBook(), dir)
	env := ruleEnv(t)
	env["COLUMNS"] = "200"
	env["GRAGAS_NAMES_FILE"] = ""
	if r := run(t, dir, env, append(append([]string{"migrate"}, migrateFlags()...), "--apply")...); r.code != 0 {
		t.Fatalf("migrate --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	installMoved(t, dir, env)
	if out != "" {
		toolAt(t, dir, env["GRAGAS_CONFIG"], realTool(t))
	}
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
	t.Log(summary)
	if out != "" {
		writeOut(t, out, "migrated-owners-rulebook-counts.txt", summary+"\n"+transcript([]string{"prove", "--apply"}, proved))
	}
	if cerr != nil || serr != nil || len(s.Data.Cells) == 0 {
		t.Errorf("no counts: coverage %v, show %v\n%s\n%s%s\n%s%s", cerr, serr, transcript([]string{"prove", "--apply"}, proved), cover.stdout, cover.stderr, shown.stdout, shown.stderr)
	}
}

// machineFree fails the test for each recording in dir that holds a path of
// this machine: the checkout, the temp folder or the home. The release tier
// prints the recordings to a public log, and a replay elsewhere would hold
// them too.
func machineFree(t *testing.T, dir string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{moduleRoot(), os.TempDir(), home} {
			if strings.Contains(string(b), p) || strings.Contains(string(b), filepath.ToSlash(p)) || strings.Contains(string(b), strings.ReplaceAll(p, `\`, `\\`)) {
				t.Errorf("the recording %s holds the path %s of this machine", e.Name(), p)
			}
		}
	}
}

// writeOut writes body to name in out.
func writeOut(t *testing.T, out, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(out, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
