package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// towardGlobex is the rule map fixture-parent publishes toward globex: a row
// for each mark a map can give.
const towardGlobex = `{"format": 1, "toward": "globex", "rows": [
  {"left": "std.errors.1", "arrived": "std.errors.1", "mark": "same", "reason": "the same demand"},
  {"left": "std.errors.2", "arrived": "std.errors.20", "mark": "tighter", "reason": "a must there"},
  {"left": "std.errors.3", "mark": "none", "reason": "globex has no such rule"},
  {"left": "std.errors.4", "arrived": "std.errors.40", "mark": "weaker", "reason": "a should there"}]}` + "\n"

// leftRelease is release 0.9.0 of fixture-parent, the one a switch leaves, with
// its rule map toward globex where mapped is true.
func leftRelease(t *testing.T, mapped bool) map[string]string {
	t.Helper()
	files := parentFiles(t)
	if mapped {
		files["rulemap/globex.json"] = towardGlobex
	}
	return files
}

// globexRelease is release 2.0.0 of globex: the stand-in's std.errors.1 as it
// is, std.errors.2 as the must std.errors.20, std.errors.4 as the should
// std.errors.40, nothing for std.errors.3, and std.errors.50 of its own.
func globexRelease(t *testing.T) map[string]string {
	t.Helper()
	files := parentFiles(t)
	files["rulebook.json"] = replaced(t, files["rulebook.json"], "0.9.0", "2.0.0", 1)
	files["rulebook.json"] = replaced(t, files["rulebook.json"], `"name": "fixture-parent"`, `"name": "globex"`, 1)
	moveRule(t, files, "std.errors.2", `"strength":"should"`, `"strength":"must"`)
	moveRule(t, files, "std.errors.2", `"id":"std.errors.2"`, `"id":"std.errors.20"`)
	moveRule(t, files, "std.errors.4", `"strength":"must"`, `"strength":"should"`)
	moveRule(t, files, "std.errors.4", `"severity":"error"`, `"severity":"warning"`)
	moveRule(t, files, "std.errors.4", `"id":"std.errors.4"`, `"id":"std.errors.40"`)
	moveRule(t, files, "std.errors.5", `"status":"retired"`, `"status":"active"`)
	moveRule(t, files, "std.errors.5", `"id":"std.errors.5"`, `"id":"std.errors.50"`)
	const rules = "core/std/rules/errors.jsonl"
	var kept []string
	for line := range strings.Lines(files[rules]) {
		if !strings.Contains(line, `"id":"std.errors.3"`) {
			kept = append(kept, line)
		}
	}
	files[rules] = strings.Join(kept, "")
	return files
}

// twoSkips are the skips of a project that is about to switch: one of a rule
// the map moves and one of a rule nothing in globex arrives at.
const twoSkips = `,"skip":[{"rule":"std.errors.2","in":["internal/legacy"],"reason":"Old code.","until":"2099-12-31","owner":"o"},` +
	`{"rule":"std.errors.3","in":["internal/legacy"],"reason":"Old code.","until":"2099-12-31","owner":"o"}]}` + "\n"

// leftPin writes the pin of the project in dir: release 0.9.0 of fixture-parent
// from source, with twoSkips.
func leftPin(t *testing.T, dir, source string) {
	t.Helper()
	pin := onePin(`"name":"fixture-parent","source":`+strconv.Quote(source)+`,"version":"0.9.0"`, `"part:std"`)
	write(t, dir, filepath.Join(".gragas", "pin.json"), strings.TrimSuffix(pin, "}\n")+twoSkips)
}

// switchableRepo is a project whose pin and lock are at release 0.9.0 of
// fixture-parent, with twoSkips, beside the folder releases the crash child
// answers every source from: it holds that release, with its rule map toward
// globex, and release 2.0.0 of globex. The child finds a release by its version
// alone, and each of the two has a version of its own.
func switchableRepo(t *testing.T) string {
	t.Helper()
	base := testenv.TempDir(t)
	dir := filepath.Join(base, "root")
	left, globex := leftRelease(t, true), globexRelease(t)
	releases := map[string]string{
		"releases/0.9.0.tag": "release fixture-parent 0.9.0\n\nfingerprint: " + fingerprintOf(t, left) + "\n",
		"releases/2.0.0.tag": "release globex 2.0.0\n\nfingerprint: " + fingerprintOf(t, globex) + "\n",
	}
	for v, files := range map[string]map[string]string{"0.9.0": left, "2.0.0": globex} {
		for name, body := range files {
			releases["releases/"+v+"/"+name] = body
		}
	}
	put(t, dir, map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": "{}\n"})
	put(t, base, releases)
	leftPin(t, dir, "https://rules.example.test/parent.git")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", left)
	return dir
}

// legacyRecord is a record of old findings of std.errors.4, which the rule map
// of leftRelease moves.
const legacyRecord = `{"format":1,"kind":"findings-tool","tool":"golangci-lint"}` + "\n" +
	`{"count":12,"file":"internal/legacy/a.go","format":1,"kind":"findings","rule":"std.errors.4","tool":"golangci-lint"}` + "\n"

// switching is a project locked at release 0.9.0 of fixture-parent, which it
// has fetched, with twoSkips and a baseline of std.errors.4, committed. Both
// rulebooks are versions folders beside it. It answers the project and the line
// that switches it.
func switching(t *testing.T, env map[string]string, mapped bool) (dir string, line []string) {
	t.Helper()
	base := evenFolder(t)
	left, globex := leftRelease(t, mapped), globexRelease(t)
	for at, files := range map[string]map[string]string{"parent/0.9.0/": left, "globex/2.0.0/": globex} {
		beside := map[string]string{}
		for name, body := range files {
			beside[at+name] = body
		}
		put(t, base, beside)
	}
	dir = filepath.Join(base, "root")
	put(t, dir, map[string]string{".gragas/pin.json": "{}\n", "go.mod": "module example.org/project\n", "internal/legacy/a.go": "package legacy\n"})
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", left)
	leftPin(t, dir, filepath.ToSlash(filepath.Join(base, "parent")))
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0)
	put(t, dir, map[string]string{".gragas/baseline.jsonl": legacyRecord})
	commitAll(t, dir, env)
	return dir, []string{"switch", "globex", "2.0.0", "--from", filepath.ToSlash(filepath.Join(base, "globex")), "--content-hash", fingerprintOf(t, globex)}
}

// evenFolder is a fresh folder whose path has the same length on every machine:
// a source is an absolute path, and a screen breaks its lines by the length of
// each word on them.
func evenFolder(t *testing.T) string {
	t.Helper()
	const length = 150
	base := filestest.Private(t)
	pad := length - len(base) - 1
	if pad < 1 {
		t.Fatalf("the folder %s is %d characters long, and the screens are drawn for %d", base, len(base), length)
	}
	dir := filepath.Join(base, strings.Repeat("f", pad))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// switchShown is what a run in dir of switching showed, with no path of the
// machine and no run's id in it.
func switchShown(line []string, r result, dir string) string {
	return strings.ReplaceAll(runMasked(scrub(transcript(line, r), dir)), filepath.ToSlash(filepath.Dir(dir)), "<beside>")
}

// switchEnv is the environment of a switch shown at 80 columns.
func switchEnv(t *testing.T) map[string]string {
	t.Helper()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", ""
	return env
}

// TestASwitchByARuleMapIsPlannedThenMovesTheProject: with the rule map of the
// rulebook it leaves, the plan has a line for each mark, says the skip that
// moves and the one that is orphaned, and writes nothing. --apply without
// --confirm, and with another name, writes nothing either: the first ends
// declined and names the rulebook to type. A --publisher whose checks the
// release does not hold is refused. With the name the pin and the lock move,
// the map's pairs are written as same, the skips and the baseline stay as
// written, and the next check finds the orphaned skip.
//
// Risk: a rule that goes away without a word, a move written with no name
// typed, or a skip that leaves out nothing and is never said again.
func TestASwitchByARuleMapIsPlannedThenMovesTheProject(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	dir, line := switching(t, env, true)
	before := filesBelow(t, dir)

	plan := run(t, dir, env, line...)
	ends(t, "switch", plan, 6, "the rule map fixture-parent publishes toward globex",
		"kept: std.errors.1 is std.errors.1", "tighter: std.errors.2 becomes std.errors.20", "weaker: std.errors.4 becomes std.errors.40",
		"gone: std.errors.3, which nothing in globex", "new: std.errors.50", "orphaned", "nothing was changed")
	if strings.Contains(plan.stdout, "a guess") {
		t.Errorf("a mark of the map is said to be a guess:\n%s", plan.stdout)
	}
	goldenShown(t, "switch-map-80", switchShown(line, plan, dir))

	unnamed := append(slices.Clip(line), "--apply")
	declined := run(t, dir, env, unnamed...)
	ends(t, "switch --apply with no --confirm", declined, 6, "declined", "--confirm globex")
	goldenShown(t, "switch-unconfirmed-80", switchShown(unnamed, declined, dir))
	misnamed := append(slices.Clip(unnamed), "--confirm", "fixture-parent")
	if r := run(t, dir, env, misnamed...); r.code == 0 {
		t.Errorf("switch --confirm of another rulebook is done:\n%s", r.stdout)
	}
	named := append(slices.Clip(unnamed), "--confirm", "globex")
	vouched := append(slices.Clip(named), "--publisher", "acme")
	refused := run(t, dir, env, vouched...)
	ends(t, "switch --publisher of no check", refused, 5, "refused", "no check of release 2.0.0 of globex is by acme")
	goldenShown(t, "switch-publisher-80", switchShown(vouched, refused, dir))
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("a switch that was not confirmed, or was refused, changed the project's files")
	}

	moved := run(t, dir, env, named...)
	ends(t, "switch --apply --confirm", moved, 0, "done")
	goldenShown(t, "switch-applied-80", switchShown(named, moved, dir))
	pin, lock := read(t, dir, filepath.Join(".gragas", "pin.json")), read(t, dir, filepath.Join(".gragas", "lock.json"))
	for _, want := range []string{`"globex"`, `/globex"`, `"2.0.0"`, `"same"`, `"std.errors.2"`, `"std.errors.20"`, `"std.errors.3"`, `"std.errors.40"`} {
		if !strings.Contains(pin, want) {
			t.Errorf("the pin lacks %s:\n%s", want, pin)
		}
	}
	if !strings.Contains(lock, `"release":"globex"`) {
		t.Errorf("the lock is not moved:\n%s", lock)
	}
	if got := read(t, dir, filepath.Join(".gragas", "baseline.jsonl")); !strings.Contains(got, `"std.errors.4"`) {
		t.Errorf("the record does not stay as written:\n%s", got)
	}

	after := run(t, dir, env, "check", "--json")
	if !strings.Contains(after.stdout, "orphaned-waiver") || !strings.Contains(after.stdout, "skip of std.errors.3 leaves out nothing") {
		t.Errorf("check after the switch does not find the orphaned skip: exit %d\n%s%s", after.code, after.stdout, after.stderr)
	}
}

// TestASwitchWithNoRuleMapPairsNothing: with no rule map on either side the
// plan says so and pairs no rule, and the yes leaves the skips and the
// baselines as they are.
//
// Risk: a hint read as what the publisher says, or one that moves a skip.
func TestASwitchWithNoRuleMapPairsNothing(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	dir, line := switching(t, env, false)
	plan := run(t, dir, env, line...)
	ends(t, "switch", plan, 6, "no rule map", "no pair: std.errors.1,", "no pair: std.errors.4,", "nothing was changed")
	goldenShown(t, "switch-guess-80", switchShown(line, plan, dir))

	was, err := os.ReadFile(filepath.Join(dir, ".gragas", "baseline.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	ends(t, "switch --apply --confirm", run(t, dir, env, append(slices.Clip(line), "--confirm", "globex", "--apply")...), 0, "done")
	pin := read(t, dir, filepath.Join(".gragas", "pin.json"))
	if !strings.Contains(pin, `"std.errors.2"`) || !strings.Contains(pin, `"std.errors.3"`) || strings.Contains(pin, "std.errors.20") || strings.Contains(pin, `"same"`) {
		t.Errorf("a hint moved a skip or paired a rule:\n%s", pin)
	}
	// the switch names the tool's comments as compared, and moves no finding
	if now := read(t, dir, filepath.Join(".gragas", "baseline.jsonl")); !strings.HasSuffix(now, string(was)) {
		t.Errorf("a hint moved a baseline:\n%s\nwas\n%s", now, was)
	}
}

// TestASwitchPairsTheRulesSameNames: with no rule map on either side, a pair
// of --same is in the plan as the person's own, and the plan writes nothing.
//
// Risk: a pair typed and left out of the plan the yes is given to.
func TestASwitchPairsTheRulesSameNames(t *testing.T) {
	t.Parallel()
	env := switchEnv(t)
	dir, line := switching(t, env, false)
	before := filesBelow(t, dir)
	line = append(slices.Clip(line), "--same", "std.errors.2=std.errors.20")
	plan := run(t, dir, env, line...)
	ends(t, "switch --same", plan, 6, "paired: std.errors.2", "no pair: std.errors.4,", "nothing was changed")
	goldenShown(t, "switch-same-80", switchShown(line, plan, dir))
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatal("a plan with --same changed the project's files")
	}
}
