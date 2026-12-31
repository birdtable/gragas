package journeys

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// The crash journey's settings, read from the environment, which this
// package alone of the tests may read: the seed the points are drawn from,
// and how many points to draw. With neither set no test draws: the points
// are the same in every run and the seed is 0, so a full run goes red on a
// change and never on a draw. A count with no seed draws a seed, which every
// failure names. The count is never below the short count, so a setting can
// only make a run longer; task crash sets the release count, and the night
// gives its own seed. The seed is there to run a failure's points again.
const (
	seedVar     = configtest.CrashSeedVar
	pointsVar   = configtest.CrashPointsVar
	shortPoints = 20
	// maxFiles is the largest plan the points are drawn over: a plan of n
	// data files has 6+2n boundaries, so the plans of 1 to 12 files have
	// 228 between them.
	maxFiles = 12
	// smallFiles is the smallest plan that has a boundary in each of the
	// five stages. The fixed points are its and those of maxFiles.
	smallFiles = 2
	// crashParts is how many tests the points are cut into, so that CI can
	// give them to different jobs: with the fixed points, one plan size each.
	crashParts = 2
	// killDeadline bounds a child started to be killed: testenv ends one
	// that outlives it, so no stopped child is left running.
	killDeadline = 2 * time.Minute
)

// The five stages of a run a boundary falls in, in run order.
func stages() []string {
	return []string{"before-intent", "after-intent", "between-files", "before-record", "after-record"}
}

// A point is one place to kill the child: a plan of files data files,
// stopped at boundary at, which falls in stage.
type point struct {
	files, at int
	stage     string
}

func (p point) String() string {
	return fmt.Sprintf("files %d, boundary %d (%s)", p.files, p.at, p.stage)
}

// crashAtPart is one part of the crash
// injection (store.recovery.2, A37, architecture 5.2 and 13). The child runs
// one scripted plan through the write path over the real file system and
// stops at a numbered boundary between two effects; the test kills it with
// SIGKILL, starts it again to recover, and reads the root and the journal
// itself: every data file before the plan and no record of the yes, or every
// one after it with the record, and no run left open. The points are drawn
// from a seed, spread over the five stages; a failure names the seed and the
// point. With no setting the points are fixed (planPoints). Every part takes
// the whole of the points and keeps its own of them (cutPart). Risk: a write path that leaves a root half written, or a record
// open, when the process dies between two of its effects.
func crashAtPart(t *testing.T, part int) {
	t.Helper()
	seed, count := crashSettings(t)
	points, want := planPoints(t, seed, count, smallFiles, maxFiles)
	t.Logf("crash: seed %d, %d points (%s go test ./internal/journeys -run '^%s$' runs them again)",
		seed, len(points), rerunWith(seed, count), t.Name())
	if len(points) != want {
		t.Fatalf("seed %d: drew %d points, want %d", seed, len(points), want)
	}
	if count >= len(stages()) {
		for _, s := range stages() {
			if !slices.ContainsFunc(points, func(p point) bool { return p.stage == s }) {
				t.Errorf("seed %d: no point falls in %s", seed, s)
			}
		}
	}
	mine := cutPart(len(points), part)
	judged, proved := make([]bool, len(points)), make([]bool, len(points))
	t.Run("points", func(t *testing.T) {
		for _, i := range mine {
			p := points[i]
			t.Run(fmt.Sprintf("killed %s at boundary %d of %d files, point %d", p.stage, p.at, p.files, i), func(t *testing.T) {
				t.Parallel()
				w := newCrashRoot(t, p.files)
				w.killAt(t, p, "")
				rep := w.recoverAfter(t)
				bad := w.check(t)
				judged[i], proved[i] = w.judged, w.judged && len(bad) == 0
				if len(bad) > 0 {
					t.Errorf("seed %d, point %d, %v: after the kill and the recovery (%+v):\n%s", seed, i, p, rep, strings.Join(bad, "\n"))
				}
			})
		}
	})
	// zero boundaries proved is a red, not a pass: a checker that found no
	// run-1 to judge proved nothing
	j, n := trues(judged), trues(proved)
	t.Logf("crash: seed %d, killed at %d of %d boundaries, %d with run-1 to judge, %d proved", seed, len(mine), len(points), j, n)
	if n == 0 {
		t.Errorf("seed %d: killed at %d boundaries and none left run-1 in the journal that the checker proved", seed, len(mine))
	}
}

// TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlanPart1 is part
// 1 of the crash injection (crashAtPart).
func TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlanPart1(t *testing.T) {
	t.Parallel()
	crashAtPart(t, 0)
}

// TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlanPart2 is part
// 2 of the crash injection (crashAtPart).
func TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlanPart2(t *testing.T) {
	t.Parallel()
	crashAtPart(t, 1)
}

// cutPart is the places, among n drawn points, of those part takes: each
// point whose place leaves part when divided by crashParts.
func cutPart(n, part int) []int {
	var out []int
	for i := part; i < n; i += crashParts {
		out = append(out, i)
	}
	return out
}

// TestTheCrashPartsTakeEveryPointOnce counts the cut without a kill, over the
// fixed points and task crash's draw: each point is in exactly one part, each
// part has a point in every stage, and each part of the fixed points holds one
// plan size. Risk: a cut that drops or repeats a boundary, so fewer are tried.
func TestTheCrashPartsTakeEveryPointOnce(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		seed  uint64
		count int
	}{{0, shortPoints}, {7, 400}} {
		points, want := planPoints(t, c.seed, c.count, smallFiles, maxFiles)
		taken, sum := make([]int, len(points)), 0
		for part := range crashParts {
			has, sizes := map[string]bool{}, map[int]bool{}
			for _, i := range cutPart(len(points), part) {
				taken[i]++
				sum++
				has[points[i].stage] = true
				sizes[points[i].files] = true
			}
			if len(has) != len(stages()) {
				t.Errorf("seed %d, %d points: part %d has points in %d stages, want %d", c.seed, c.count, part+1, len(has), len(stages()))
			}
			if c.seed == 0 && len(sizes) != 1 {
				t.Errorf("the fixed points of part %d are of %d plan sizes, want 1", part+1, len(sizes))
			}
		}
		if len(points) != want || sum != want {
			t.Errorf("seed %d, %d points asked for: %d points, the parts hold %d, want %d", c.seed, c.count, len(points), sum, want)
		}
		for i, n := range taken {
			if n != 1 {
				t.Errorf("seed %d, %d points: point %d is in %d parts, want 1", c.seed, c.count, i, n)
			}
		}
	}
}

// TestTheCrashSettingsDrawOnlyWhenASeedOrACountIsSet holds what the two
// settings give: no draw with neither, and a red for a text that is neither a
// seed nor a count. Risk: a run that draws when nobody asked it to.
func TestTheCrashSettingsDrawOnlyWhenASeedOrACountIsSet(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, seed, count string
		draws             bool
		points            int
	}{
		{"neither set draws nothing", "", "", false, shortPoints},
		{"seed 0 is no seed", "0", "", false, shortPoints},
		{"a seed draws the short count", "41", "", true, shortPoints},
		{"a count draws a seed", "", "400", true, 400},
		{"a seed and a count are both kept", "41", "400", true, 400},
		{"a count never shortens a run", "41", "3", true, shortPoints},
	} {
		seed, count, err := settingsFrom(c.seed, c.count)
		if err != nil || (seed != 0) != c.draws || count != c.points {
			t.Errorf("%s: seed %d and %d points (%v); want a draw %t and %d points", c.name, seed, count, err, c.draws, c.points)
		}
	}
	for _, c := range []struct{ name, seed, count string }{
		{"a seed that is no number", "x", ""},
		{"a count of none", "", "0"},
		{"a count that is no number", "", "x"},
	} {
		if _, _, err := settingsFrom(c.seed, c.count); err == nil {
			t.Errorf("%s is taken", c.name)
		}
	}
}

// TestWithNoSettingNoCrashTestDraws holds what a full run kills, with no
// kill: with seed 0 the plan's points, a command's and a roll-back's stops are
// the same on each call and cover each stage; one seed gives the same ones
// twice; and the night's count takes every boundary.
// Risk: a full run red on a draw it has nothing to do with, or a night that
// tries less than all.
func TestWithNoSettingNoCrashTestDraws(t *testing.T) {
	t.Parallel()
	small := boundaryMap(t, smallFiles)[smallFiles]
	for _, s := range stages() {
		if !slices.Contains(small, s) {
			t.Errorf("a plan of %d files has no boundary %s", smallFiles, s)
		}
	}
	// a command's run with a record and one without
	record := []string{"before-intent", "after-intent", "after-intent", "between-files", "between-files", "after-record", "after-record", "after-record"}
	bare := []string{"before-intent", "after-intent", "after-intent", "between-files", "between-files", "between-files", "between-files"}
	for _, seed := range []uint64{0, 41} {
		first, want := planPoints(t, seed, shortPoints, smallFiles, maxFiles)
		second, _ := planPoints(t, seed, shortPoints, smallFiles, maxFiles)
		if !slices.Equal(first, second) || len(first) != want {
			t.Errorf("seed %d: two calls give %v and %v, want the same %d points", seed, first, second, want)
		}
		for _, s := range stages() {
			if !slices.ContainsFunc(first, func(p point) bool { return p.stage == s }) {
				t.Errorf("seed %d: no point of the plan falls %s", seed, s)
			}
		}
		for _, run := range [][]string{record, bare} {
			a, b := killPoints(seed, run, minPoints, false), killPoints(seed, run, minPoints, false)
			if !slices.Equal(a, b) || len(a) != minPoints {
				t.Errorf("seed %d: two calls give boundaries %v and %v of %v, want the same %d", seed, a, b, run, minPoints)
			}
		}
		stop, again := rollStops(seed, 5), rollStops(seed, 5)
		for i := range 5 {
			for _, n := range []int{1, 7, 40} {
				if at := stop(i, n); at != again(i, n) || at < 0 || at >= n {
					t.Errorf("seed %d: the stop of point %d among %d boundaries is %d, then %d", seed, i, n, at, again(i, n))
				}
			}
		}
	}
	if got := rollStops(0, 1)(0, 7); got != 3 {
		t.Errorf("with no seed a roll-back of 7 boundaries stops at %d, want its middle, 3", got)
	}
	// the plan: one point of each stage at each of two sizes
	fixed, _ := planPoints(t, 0, shortPoints, smallFiles, maxFiles)
	var got, want []string
	for _, p := range fixed {
		got = append(got, fmt.Sprintf("%s %d", p.stage, p.files))
	}
	for _, s := range stages() {
		want = append(want, fmt.Sprintf("%s %d", s, smallFiles), fmt.Sprintf("%s %d", s, maxFiles))
	}
	if !slices.Equal(got, want) {
		t.Errorf("the plan's fixed points are %q, want %q", got, want)
	}
	// a command: the middle of each stage, and of a run with no record its
	// last boundary, which is judged as after one
	for _, c := range []struct {
		run  []string
		want []int
	}{{record, []int{0, 2, 4, 6}}, {bare, []int{0, 2, 4, 6}}} {
		if got := killPoints(0, c.run, minPoints, false); !slices.Equal(got, c.want) {
			t.Errorf("the fixed boundaries of %v are %v, want %v", c.run, got, c.want)
		}
	}
	all := 0
	for _, at := range boundaryMap(t, allSizes()...) {
		all += len(at)
	}
	if points, _ := planPoints(t, 7, 400, smallFiles, maxFiles); len(points) != all {
		t.Errorf("the night's count takes %d of the plan's %d boundaries", len(points), all)
	}
	for _, run := range [][]string{record, bare} {
		if at := killPoints(7, run, minPoints, true); len(at) != len(run) {
			t.Errorf("the night's count takes %d of a command's %d boundaries", len(at), len(run))
		}
	}
}

// TestTheCrashCheckerGoesRedOnAPlantedRecordFirstWrite: the checker is held
// to a planted bug, a write path that appends the record of the yes before it
// writes the data and outside the journal. At a point in each stage the
// planted run is red, and the same point without the plant is green. Risk: a
// checker that passes every root and so proves nothing.
func TestTheCrashCheckerGoesRedOnAPlantedRecordFirstWrite(t *testing.T) {
	t.Parallel()
	seed, _ := crashSettings(t)
	points, _ := planPoints(t, seed, len(stages()), smallFiles)
	for _, p := range points {
		t.Run(p.stage, func(t *testing.T) {
			t.Parallel()
			planted := newCrashRoot(t, p.files)
			planted.killAt(t, p, "record-first")
			planted.recoverAfter(t)
			if bad := planted.check(t); len(bad) == 0 {
				t.Errorf("seed %d, %v: the planted record-first write passed the checker", seed, p)
			}
			clean := newCrashRoot(t, p.files)
			clean.killAt(t, p, "")
			clean.recoverAfter(t)
			if bad := clean.check(t); len(bad) > 0 {
				t.Errorf("seed %d, %v: the clean control failed the checker:\n%s", seed, p, strings.Join(bad, "\n"))
			}
		})
	}
}

// TestTheCrashCheckerGoesRedWhenItHasNoRunToJudge: the checker is held to a
// journal that lists no run, which is what a reader blind to the journal's
// form sees. A plan killed between its files and recovered is
// green; the same root with its journal emptied after the recovery is red,
// and red only for having no run-1 to judge. Risk: a checker that passes
// every root because it reads no run, so the kill proves nothing.
func TestTheCrashCheckerGoesRedWhenItHasNoRunToJudge(t *testing.T) {
	t.Parallel()
	m := boundaryMap(t, 3)
	at := slices.Index(m[3], "between-files")
	if at < 0 {
		t.Fatal("a plan of 3 files has no boundary between its files")
	}
	w := newCrashRoot(t, 3)
	w.killAt(t, point{files: 3, at: at, stage: "between-files"}, "")
	w.recoverAfter(t)
	if bad := w.check(t); len(bad) > 0 || !w.judged {
		t.Fatalf("the control was judged %t and the checker said %q; want run-1 judged and green", w.judged, bad)
	}
	emptyJournals(t, w.journal)
	bad := w.check(t)
	if w.judged || len(bad) != 1 || !strings.Contains(bad[0], "no run to judge") {
		t.Errorf("over an emptied journal the checker was judged %t and said %q; want only that it has no run to judge", w.judged, bad)
	}
}

// emptyJournals empties every file journal under dir, each root's .files/journal,
// as a planted blind reader: the file stays, and lists no run.
func emptyJournals(t *testing.T, dir string) {
	t.Helper()
	n := 0
	for _, e := range repotest.ListOrNone(t, dir, "") {
		if e.Dir || path.Base(e.Path) != "journal" || !strings.HasSuffix(path.Dir(e.Path), ".files") {
			continue
		}
		n++
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(e.Path)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if n == 0 {
		t.Fatalf("no journal to empty under %s", dir)
	}
}

// TestARecoveryThatCannotPutAFileBackLeavesTheRunOpenAndTheCheckerRed: a
// kept copy changed after the kill is not the file its copy record names, so
// the recovery refuses to write it back and fails, the killed run stays open,
// and the checker says so by the run's id. Risk: a recovery that writes back
// bytes it cannot vouch for, or closes a run it did not put back.
func TestARecoveryThatCannotPutAFileBackLeavesTheRunOpenAndTheCheckerRed(t *testing.T) {
	t.Parallel()
	m := boundaryMap(t, 3)
	at := slices.Index(m[3], "between-files")
	if at < 0 {
		t.Fatal("a plan of 3 files has no boundary between its files")
	}
	w := newCrashRoot(t, 3)
	w.killAt(t, point{files: 3, at: at, stage: "between-files"}, "")
	copies, err := filepath.Glob(filepath.Join(w.journal, "*.files", "copies", "run-1", "*"))
	if err != nil || len(copies) == 0 {
		t.Fatalf("no kept copy of run-1 to change (%v)", err)
	}
	for _, c := range copies {
		filestest.WriteFile(t, c, []byte("changed after the kill\n"))
	}
	res := w.recoverRun(t)
	rep := reportOf(t, res)
	if res.code == 0 || rep.Word == "done" || rep.Failure == "" || !strings.Contains(res.stderr, "run-1") {
		t.Errorf("the recovery over a changed copy exited %d with %+v, stderr %q; want a failure naming run-1", res.code, rep, res.stderr)
	}
	bad := w.check(t)
	if !slices.ContainsFunc(bad, func(s string) bool { return strings.Contains(s, "run run-1 is open") }) {
		t.Errorf("the checker said %q; want the open run named", bad)
	}
}

// rollingBack is the stage of every boundary of a recovery's roll-back.
const rollingBack = "rolling-back"

// TestACrashInsideTheRollBackIsRolledBackAgain: a roll-back can be killed
// too, and the next recovery finishes it (A37). For points of the plan,
// fixed or drawn from the seed, a first root is killed there and recovered to its
// end, to count the boundaries of the roll-back; a point that leaves no run
// open has none and is passed over, and at least one point must have them.
// A second root is killed at the same point, its recovery is stopped at a
// boundary of the roll-back (rollStops) and killed with SIGKILL,
// and a third run recovers it. The checker holds the root as it holds
// every other. Planted failure: the close journalled before the files are
// put back. Risk: a roll-back that cannot itself be interrupted.
func TestACrashInsideTheRollBackIsRolledBackAgain(t *testing.T) {
	t.Parallel()
	seed, count := crashSettings(t)
	sizes := []int{maxFiles}
	if seed != 0 {
		sizes = allSizes()
	}
	m := boundaryMap(t, sizes...)
	for n, at := range m {
		// a kill before the intent leaves nothing to roll back
		m[n] = slices.Clone(at)
		for i, s := range m[n] {
			if s == "before-intent" {
				m[n][i] = ""
			}
		}
	}
	draw := drawPoints
	if seed == 0 {
		draw = func(_ uint64, n int, m map[int][]string) []point { return fixedPoints(n, m) }
	}
	points := draw(seed^0x5bd1e995, max(len(stages()), count/4), m)
	stop := rollStops(seed, len(points))
	t.Logf("crash in the roll-back: seed %d, %d points", seed, len(points))
	rolled := make([]bool, len(points))
	t.Run("points", func(t *testing.T) {
		for i, p := range points {
			t.Run(fmt.Sprintf("killed %s at boundary %d of %d files, then in the roll-back, point %d", p.stage, p.at, p.files, i), func(t *testing.T) {
				t.Parallel()
				first := newCrashRoot(t, p.files)
				first.killAt(t, p, "")
				rep := first.recoverAfter(t)
				if len(rep.Points) == 0 {
					return // nothing was open, so there is no roll-back to kill
				}
				rolled[i] = true
				at := stop(i, len(rep.Points))
				w := newCrashRoot(t, p.files)
				w.killAt(t, p, "")
				w.killRecoveryAt(t, at)
				again := w.recoverAfterAs(t, "run-3")
				if bad := w.check(t); len(bad) > 0 {
					t.Errorf("seed %d, point %d, %v, killed again at boundary %d of %d of the roll-back: after the second recovery (%+v):\n%s",
						seed, i, p, at, len(rep.Points), again, strings.Join(bad, "\n"))
				}
			})
		}
	})
	if !slices.Contains(rolled, true) {
		t.Errorf("seed %d: no point drawn left a run to roll back, so no roll-back was killed", seed)
	}
}

// TestACrashCutsAnAppendAtEveryByte: the record of the yes, one short line,
// is cut part way by a kill, at every byte boundary of the line and its
// newline, from none of it to all of it: the child leaves the file holding
// what it held and that much of the append, says so, and is killed with
// SIGKILL. The recovery reads each cut as the run's own torn write, never a
// person's edit: it ends done, settling run-1, and the checker holds the root
// to before the plan with no run open. Its control is a cut a person then
// changed, a byte the line does not have, which the recovery refuses to
// overwrite, ending failed with run-1 still open. Risk: a crash inside an
// append that leaves the root for a person to copy back by hand.
func TestACrashCutsAnAppendAtEveryByte(t *testing.T) {
	t.Parallel()
	// The child cuts bytes it builds itself, and the record a whole run
	// leaves is the write path's own: each cut is held to a prefix of it, so
	// a child whose append drifts from the write path's is red here, and its
	// cuts never go on proving a format gragas no longer writes. A record
	// that is not there, one that ends in its newline, and one whose last
	// line is left unterminated, which an append ends first.
	for _, seed := range []string{"", `{"seed":1}` + "\n", `{"seed":1}`} {
		t.Run(fmt.Sprintf("after %q", seed), func(t *testing.T) {
			t.Parallel()
			cutsAt(t, seed)
		})
	}
}

// cutsAt cuts the record's append, over a record that holds seed, at every
// byte boundary of what a whole run adds, and holds each cut to the whole
// run's bytes and each recovery to done with the root before.
func cutsAt(t *testing.T, seed string) {
	t.Helper()
	seeded := func(t *testing.T) *crashRoot {
		t.Helper()
		w := newCrashRoot(t, 1)
		if seed != "" {
			filestest.WriteFile(t, filepath.Join(w.root, crashRecord), []byte(seed))
		}
		return w
	}
	whole := seeded(t)
	whole.crash(t, "apply", "-run", "run-1", "-files", "1")
	all, err := os.ReadFile(filepath.Join(whole.root, crashRecord))
	if err != nil || !bytes.HasPrefix(all, []byte(seed)) || len(all)-len(seed) < 2 || len(all)-len(seed) > 128 {
		t.Fatalf("the whole run's record is %q (%v): want %q and one short line", all, err, seed)
	}
	line := all[len(seed):]
	torn := func(t *testing.T, n int) *crashRoot {
		t.Helper()
		w := seeded(t)
		w.stage = "before-record"
		w.kill(t, fmt.Sprintf("the record cut at %d", n), fmt.Sprintf("stopped torn %d\n", n),
			"apply", "-run", "run-1", "-files", "1", "-tear", strconv.Itoa(n))
		return w
	}
	for n := range len(line) + 1 {
		t.Run(fmt.Sprintf("cut at %d of %d", n, len(line)), func(t *testing.T) {
			t.Parallel()
			w := torn(t, n)
			if !w.openAtKill {
				t.Fatalf("the kill inside the append left run-1 closed")
			}
			got, err := os.ReadFile(filepath.Join(w.root, crashRecord))
			if want := all[:len(seed)+n]; (err != nil && len(want) > 0) || !bytes.Equal(got, want) {
				t.Fatalf("the cut at %d left %s holding %q (%v), want %q: the child's append is not the write path's", n, crashRecord, got, err, want)
			}
			w.recoverAfter(t)
			if seed == "" {
				if bad := w.check(t); len(bad) > 0 {
					t.Errorf("the record cut at %d of %d: after the recovery:\n%s", n, len(line), strings.Join(bad, "\n"))
				}
				return
			}
			if got, err := os.ReadFile(filepath.Join(w.root, crashRecord)); err != nil || string(got) != seed {
				t.Errorf("after the recovery %s holds %q (%v), want %q as it was before the run", crashRecord, got, err, seed)
			}
			if open := w.openRuns(t); len(open) > 0 {
				t.Errorf("after the recovery runs %v are open, want none", open)
			}
		})
	}
	if seed != "" {
		return
	}
	t.Run("a cut a person changed", func(t *testing.T) {
		t.Parallel()
		w := torn(t, 3)
		edited := append(slices.Clone(line[:3]), '#')
		filestest.WriteFile(t, filepath.Join(w.root, crashRecord), edited)
		res := w.recoverRun(t)
		if rep := reportOf(t, res); res.code == 0 || rep.Word == "done" || !strings.Contains(res.stderr, crashRecord+` holds what run "run-1" never wrote`) {
			t.Errorf("the recovery over a person's edit exited %d with %+v, stderr %q; want it refused, naming %s", res.code, rep, res.stderr, crashRecord)
		}
		if got, err := os.ReadFile(filepath.Join(w.root, crashRecord)); err != nil || !bytes.Equal(got, edited) {
			t.Errorf("%s holds %q (%v), want the person's %q kept", crashRecord, got, err, edited)
		}
		if open := w.openRuns(t); !slices.Contains(open, "run-1") {
			t.Errorf("open runs %v, want run-1 still open", open)
		}
	})
}

// drawnSeed is the seed of a process that was given a count and no seed,
// drawn on the first call.
func drawnSeed() (uint64, error) {
	b.seedOnce.Do(func() {
		var raw [8]byte
		_, b.seedErr = rand.Read(raw[:])
		b.seed = binary.LittleEndian.Uint64(raw[:]) | 1
	})
	return b.seed, b.seedErr
}

// crashSettings reads the seed and the count from the environment.
func crashSettings(t *testing.T) (seed uint64, count int) {
	t.Helper()
	seed, count, err := settingsFrom(os.Getenv(seedVar), os.Getenv(pointsVar))
	if err != nil {
		t.Fatal(err)
	}
	return seed, count
}

// settingsFrom is the seed and the count of the two settings' texts: seed 0,
// which draws nothing, when neither names a seed or a count.
func settingsFrom(seedText, countText string) (seed uint64, count int, err error) {
	if seedText != "" {
		if seed, err = strconv.ParseUint(seedText, 10, 64); err != nil {
			return 0, 0, fmt.Errorf("%s is %q: want a seed, a whole number", seedVar, seedText)
		}
	}
	count = shortPoints
	if countText == "" {
		return seed, count, nil
	}
	n, err := strconv.Atoi(countText)
	if err != nil || n < 1 {
		return 0, 0, fmt.Errorf("%s is %q: want a count of 1 or more", pointsVar, countText)
	}
	if seed == 0 {
		if seed, err = drawnSeed(); err != nil {
			return 0, 0, err
		}
	}
	return seed, max(n, shortPoints), nil
}

// rerunWith says what to set to run the same points again. With seed 0 that
// is nothing: a count alone draws a new seed.
func rerunWith(seed uint64, count int) string {
	if seed == 0 {
		return "with neither " + seedVar + " nor " + pointsVar + " set,"
	}
	return fmt.Sprintf("%s=%d %s=%d", seedVar, seed, pointsVar, count)
}

// allSizes is every plan size the points are drawn over.
func allSizes() []int {
	out := make([]int, maxFiles)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// planPoints is the points of the plan for a seed and a count, and how many
// there must be. With seed 0 they are one of each stage at each of the fixed
// sizes; with a seed, count points drawn over every size.
func planPoints(t *testing.T, seed uint64, count int, fixed ...int) ([]point, int) {
	t.Helper()
	if seed == 0 {
		n := len(stages()) * len(fixed)
		return fixedPoints(n, boundaryMap(t, fixed...)), n
	}
	m := boundaryMap(t, allSizes()...)
	return drawPoints(seed, count, m), wantPoints(count, m)
}

// fixedPoints is up to n points of the sizes of m that draw nothing: each
// stage in turn and, within it, each size from the smallest, the middle
// boundary of the stage first.
func fixedPoints(n int, m map[int][]string) []point {
	var rows [][]point
	for _, s := range stages() {
		for _, files := range slices.Sorted(maps.Keys(m)) {
			var of []point
			for at, got := range m[files] {
				if got == s {
					of = append(of, point{files: files, at: at, stage: s})
				}
			}
			rows = append(rows, middleFirst(of))
		}
	}
	return roundRobin(n, rows)
}

// middleFirst is s with its middle element first, then its first, its last
// and the rest.
func middleFirst[T any](s []T) []T {
	if len(s) < 2 {
		return s
	}
	mid, last := len(s)/2, len(s)-1
	out := []T{s[mid], s[0]}
	if mid != last {
		out = append(out, s[last])
	}
	for i := 1; i < last; i++ {
		if i != mid {
			out = append(out, s[i])
		}
	}
	return out
}

// roundRobin takes up to n elements, one of each row in turn until the rows
// are empty.
func roundRobin[T any](n int, rows [][]T) []T {
	var out []T
	for i := 0; len(out) < n; i++ {
		took := false
		for _, row := range rows {
			if len(out) < n && i < len(row) {
				out, took = append(out, row[i]), true
			}
		}
		if !took {
			break
		}
	}
	return out
}

// rollStops is where each of points recoveries is killed, as a function of
// its place and of how many boundaries its roll-back has: the middle one with
// seed 0, else one drawn from the seed.
func rollStops(seed uint64, points int) func(i, boundaries int) int {
	if seed == 0 {
		return func(_, boundaries int) int { return boundaries / 2 }
	}
	// A seeded draw, so a failure can name its points; not a secret.
	r := configtest.NewDraw(seed ^ 0xc2b2ae3d27d4eb4f)
	stops := make([]uint64, points)
	for i := range stops {
		stops[i] = r.Uint64()
	}
	return func(i, boundaries int) int { return int(stops[i] % uint64(boundaries)) }
}

// boundaryMap runs the plan of each of sizes once to its end and reads the
// stage of every boundary it numbered: map[files][boundary] is the stage.
// Each size is run once for the whole package, one after another, by the first
// test that asks for it: a run that takes a test's parallel slot while it
// waits for another would starve the runs of the slots they need. Each
// caller gets a copy it may change.
func boundaryMap(t *testing.T, sizes ...int) map[int][]string {
	t.Helper()
	out := make(map[int][]string, len(sizes))
	for _, n := range sizes {
		once, _ := b.bounds.LoadOrStore(n, &sizeBounds{})
		got := once.(*sizeBounds)
		got.once.Do(func() {
			t.Run(fmt.Sprintf("a plan of %d files numbers its boundaries", n), func(t *testing.T) {
				got.stages = fullRun(t, n)
			})
		})
		if len(got.stages) == 0 {
			t.Fatalf("the full run of %d files numbered no boundary", n)
		}
		out[n] = slices.Clone(got.stages)
	}
	return out
}

// fullRun runs the plan of n files to its end, holds the root it leaves to
// the checker, and answers the stage of each boundary.
func fullRun(t *testing.T, n int) []string {
	t.Helper()
	w := newCrashRoot(t, n)
	res := w.crash(t, "apply", "-run", "run-1", "-files", strconv.Itoa(n))
	if res.code != 0 {
		t.Fatalf("the full run of %d files exited %d: %s", n, res.code, res.stderr)
	}
	var out []string
	for i, line := range strings.Split(strings.TrimSpace(res.stdout), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] != "point" || f[1] != strconv.Itoa(i) || !slices.Contains(stages(), f[2]) {
			t.Fatalf("the full run of %d files said %q at line %d", n, line, i)
		}
		out = append(out, f[2])
	}
	if bad := w.check(t); len(bad) > 0 {
		t.Fatalf("the full run of %d files left:\n%s", n, strings.Join(bad, "\n"))
	}
	return out
}

// wantPoints is how long a draw of count points from m is: count, or every
// boundary of m where there are fewer.
func wantPoints(count int, m map[int][]string) int {
	all := 0
	for _, at := range m {
		all += len(at)
	}
	return min(count, all)
}

// drawPoints draws count points from seed, taking each stage in turn so
// every stage is hit, and never one point twice. A stage whose points are
// all drawn is passed over.
func drawPoints(seed uint64, count int, m map[int][]string) []point {
	by := map[string][]point{}
	for n := 1; n <= maxFiles; n++ {
		for at, s := range m[n] {
			by[s] = append(by[s], point{files: n, at: at, stage: s})
		}
	}
	// A seeded draw, so a failure can name its points; not a secret.
	r := configtest.NewDraw(seed ^ 0x9e3779b97f4a7c15)
	for _, s := range stages() {
		r.Shuffle(len(by[s]), func(i, j int) { by[s][i], by[s][j] = by[s][j], by[s][i] })
	}
	var out []point
	for len(out) < count {
		took := false
		for _, s := range stages() {
			if len(out) == count || len(by[s]) == 0 {
				continue
			}
			out = append(out, by[s][0])
			by[s] = by[s][1:]
			took = true
		}
		if !took {
			break
		}
	}
	return out
}

// A crashRoot is one point's folders: the root the plan writes, and the
// journal folder its lock, journal and copies live in.
type crashRoot struct {
	root, journal string
	files         int
	// openAtKill is whether the journal held run-1 open once the child died.
	openAtKill bool
	// stage is the stage the plan was killed in, and judged whether the
	// last check found run-1 in the journal to judge.
	stage  string
	judged bool
}

// newCrashRoot is a root seeded for a plan of n files: each rule the plan
// replaces holds its before, and no file the plan makes is there.
func newCrashRoot(t *testing.T, n int) *crashRoot {
	t.Helper()
	base := testenv.TempDir(t)
	w := &crashRoot{root: filepath.Join(base, "root"), journal: filepath.Join(base, "journal"), files: n}
	for _, d := range []string{"rules", "state"} {
		if err := os.MkdirAll(filepath.Join(w.root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range crashData(n) {
		if strings.HasPrefix(p, "rules/") {
			filestest.WriteFile(t, filepath.Join(w.root, p), []byte(crashBefore))
		}
	}
	return w
}

// The child's script, as cmd/gragas-crash writes it: what a rule holds
// before the plan, what every data file holds after it, and the file the
// record of the yes is appended to.
const (
	crashBefore = "status: active\n"
	crashAfter  = "status: retired\n"
	crashRecord = "history.jsonl"
)

// crashData is the plan's data files, as cmd/gragas-crash's DataPaths
// names them: every third one, from the second, made under state/.
func crashData(n int) []string {
	out := make([]string, 0, n)
	for i := range n {
		if i%3 == 1 {
			out = append(out, fmt.Sprintf("state/new%02d.yaml", i))
			continue
		}
		out = append(out, fmt.Sprintf("rules/r%02d.yaml", i))
	}
	return out
}

// crash runs the child to its end over this root.
func (w *crashRoot) crash(t *testing.T, args ...string) result {
	t.Helper()
	c := w.command(t, args...)
	var out, errb strings.Builder
	c.Stdout, c.Stderr = &out, &errb
	code := 0
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("could not run gragas-crash: %v", err)
		}
		code = ee.ExitCode()
	}
	return result{stdout: out.String(), stderr: errb.String(), code: code}
}

func (w *crashRoot) command(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	bin := testenv.Build("cmd/gragas-crash").Path()
	if bin == "" {
		t.Fatalf("gragas-crash did not build:\n%s", configtest.GoSaid(testenv.Build("cmd/gragas-crash").Run().Stderr))
	}
	return commandOf(t, bin, w.root, nil, append([]string{args[0], "-root", w.root, "-state", w.journal}, args[1:]...)...)
}

// killAt starts the plan, waits for the child to say it stopped at p, and
// kills it with SIGKILL, as a crash would end it.
func (w *crashRoot) killAt(t *testing.T, p point, plant string) {
	t.Helper()
	args := []string{"apply", "-run", "run-1", "-files", strconv.Itoa(p.files), "-stop", strconv.Itoa(p.at)}
	if plant != "" {
		args = append(args, "-plant", plant)
	}
	w.stage = p.stage
	w.kill(t, p.String(), fmt.Sprintf("stopped %d %s\n", p.at, p.stage), args...)
}

// killRecoveryAt starts a recovery, run-2, waits for it to say it stopped
// at boundary at of its roll-back, and kills it with SIGKILL.
func (w *crashRoot) killRecoveryAt(t *testing.T, at int) {
	t.Helper()
	w.kill(t, fmt.Sprintf("the recovery at boundary %d", at), fmt.Sprintf("stopped %d %s\n", at, rollingBack),
		"recover", "-run", "run-2", "-stop", strconv.Itoa(at))
}

// kill starts the child with args, waits for it to say want, and kills it
// with SIGKILL; what names the stop in a failure.
func (w *crashRoot) kill(t *testing.T, what, want string, args ...string) {
	t.Helper()
	// The child's flags name its root and its journal, so it needs no folder or
	// variable of its own and testenv starts it in the isolated environment.
	onRunnerAlone(t, configtest.Inherited(), args)
	ctx, cancel := context.WithTimeout(t.Context(), killDeadline)
	defer cancel()
	run, err := testenv.Build("cmd/gragas-crash").Start(ctx, append([]string{args[0], "-root", w.root, "-state", w.journal}, args[1:]...)...)
	if err != nil {
		t.Fatalf("%s: gragas-crash did not start: %v", what, err)
	}
	line, err := bufio.NewReader(run.Stdout()).ReadString('\n')
	if err != nil || line != want {
		_ = run.Kill()
		res := run.Wait()
		t.Fatalf("%s: the child said %q (%v), stderr %q; want %q", what, line, err, res.Stderr, want)
	}
	if err := run.Kill(); err != nil {
		t.Fatal(err)
	}
	if res := run.Wait(); res.Code != -1 {
		t.Fatalf("%s: the child was not ended by the kill: code %d, stderr %q", what, res.Code, res.Stderr)
	}
	w.openAtKill = slices.Contains(w.openRuns(t), "run-1")
}

// A recoverReport is what the child's recover says, a line each: its word,
// each run it settled, the kind of a failure, and the stage of each
// boundary of its roll-back.
type recoverReport struct {
	Word, Failure string
	Recovered     []string
	Points        []string
}

// reportOf reads the recover child's lines.
func reportOf(t *testing.T, res result) recoverReport {
	t.Helper()
	rep := recoverReport{Recovered: []string{}}
	for line := range strings.SplitSeq(strings.TrimSuffix(res.stdout, "\n"), "\n") {
		key, value, ok := strings.Cut(line, " ")
		switch {
		case !ok:
			t.Fatalf("the recovery exited %d and said %q, not its report (stderr %q)", res.code, res.stdout, res.stderr)
		case key == "word":
			rep.Word = value
		case key == "recovered":
			rep.Recovered = append(rep.Recovered, value)
		case key == "failure":
			rep.Failure = value
		case key == "point":
			at, stage, _ := strings.Cut(value, " ")
			if at != strconv.Itoa(len(rep.Points)) || stage != rollingBack {
				t.Fatalf("the recovery said %q, not the next boundary of its roll-back", line)
			}
			rep.Points = append(rep.Points, stage)
		default:
			t.Fatalf("the recovery said %q, a line its report has no place for", line)
		}
	}
	return rep
}

func (w *crashRoot) recoverRun(t *testing.T) result {
	t.Helper()
	return w.recoverRunAs(t, "run-2")
}

func (w *crashRoot) recoverRunAs(t *testing.T, run string) result {
	t.Helper()
	return w.crash(t, "recover", "-run", run)
}

// recoverAfter starts the child again to recover, as run-2, and holds it to
// its word: done, having settled run-1 exactly when the kill left it open.
func (w *crashRoot) recoverAfter(t *testing.T) recoverReport {
	t.Helper()
	return w.recoverAfterAs(t, "run-2")
}

// recoverAfterAs is recoverAfter as the run id run.
func (w *crashRoot) recoverAfterAs(t *testing.T, run string) recoverReport {
	t.Helper()
	res := w.recoverRunAs(t, run)
	rep := reportOf(t, res)
	want := []string{}
	if w.openAtKill {
		want = []string{"run-1"}
	}
	if res.code != 0 || rep.Word != "done" || !slices.Equal(rep.Recovered, want) {
		t.Errorf("the recovery exited %d with %+v; want done, recovering %q", res.code, rep, want)
	}
	return rep
}

// listed is each run of the journal and its state, open or the outcome its
// close records, as the Journal port answers them through the child's
// records mode, the listing journal list prints. The checker never reads
// the fields of a line, so a form of the line that moves cannot blind it,
// and a journal the port refuses fails the test.
func (w *crashRoot) listed(t *testing.T) map[string]string {
	t.Helper()
	res := w.crash(t, "records")
	if res.code != 0 {
		t.Fatalf("the journal could not be read through the port: exit %d\n%s", res.code, res.stderr)
	}
	out := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSuffix(res.stdout, "\n"), "\n") {
		if line == "" {
			continue
		}
		rest, ok := strings.CutPrefix(line, "run ")
		run, state, cut := strings.Cut(rest, " ")
		if !ok || !cut || run == "" || state == "" {
			t.Fatalf("the child's records said %q, not a run and its state", line)
		}
		out[run] = state
	}
	return out
}

// openRuns is the runs the journal holds with no close.
func (w *crashRoot) openRuns(t *testing.T) []string {
	t.Helper()
	var out []string
	for run, state := range w.listed(t) {
		if state == "open" {
			out = append(out, run)
		}
	}
	slices.Sort(out)
	return out
}

// check reads the root from its bytes and the journal through the port, and
// says what is wrong: the data files all before the plan and no record of
// the yes, or all after it and the one record, no other file in the root, no
// run open, and run-1 closed done exactly when the root is after. A plan
// killed past its intent journalled run-1, so a journal that lists no run-1
// then is a checker with no run to judge, and red: a check that proves
// nothing never passes.
func (w *crashRoot) check(t *testing.T) []string {
	t.Helper()
	var bad []string
	before, after := 0, 0
	for _, p := range crashData(w.files) {
		data, err := os.ReadFile(filepath.Join(w.root, p))
		switch {
		case errors.Is(err, fs.ErrNotExist) && strings.HasPrefix(p, "state/"):
			before++
		case err != nil:
			bad = append(bad, fmt.Sprintf("%s: %v", p, err))
		case string(data) == crashAfter:
			after++
		case string(data) == crashBefore && strings.HasPrefix(p, "rules/"):
			before++
		default:
			bad = append(bad, fmt.Sprintf("%s holds %q, neither before nor after the plan", p, data))
		}
	}
	if before > 0 && after > 0 {
		bad = append(bad, fmt.Sprintf("%d data files are before the plan and %d after it", before, after))
	}
	applied := after == w.files
	record, err := os.ReadFile(filepath.Join(w.root, crashRecord))
	lines := strings.Split(strings.TrimSuffix(string(record), "\n"), "\n")
	switch {
	case errors.Is(err, fs.ErrNotExist) || len(record) == 0:
		if applied {
			bad = append(bad, "the data is after the plan and there is no record of the yes")
		}
	case err != nil:
		bad = append(bad, fmt.Sprintf("%s: %v", crashRecord, err))
	case !applied:
		bad = append(bad, fmt.Sprintf("the data is before the plan and %s holds %q", crashRecord, record))
	case len(lines) != 1 || !strings.HasPrefix(lines[0], `{"plan":"sha256:`):
		bad = append(bad, fmt.Sprintf("the data is after the plan and %s holds %q, not one record of the plan", crashRecord, record))
	}
	bad = append(bad, w.strays(t)...)
	runs := w.listed(t)
	for _, run := range slices.Sorted(maps.Keys(runs)) {
		if runs[run] == "open" {
			bad = append(bad, fmt.Sprintf("run %s is open: the journal holds no close of it", run))
		}
	}
	got, listed := runs["run-1"]
	w.judged = listed
	if !listed && w.stage != "" && w.stage != "before-intent" {
		bad = append(bad, fmt.Sprintf("killed %s, the journal lists no run-1: the checker has no run to judge", w.stage))
	}
	if got == "open" {
		got = ""
	}
	switch {
	case applied && got != "done":
		bad = append(bad, fmt.Sprintf("the root is after the plan and run-1 closed %q, not done", got))
	case !applied && got == "done":
		bad = append(bad, "the root is before the plan and run-1 closed done")
	}
	return bad
}

// strays is every file in the root the plan does not name.
func (w *crashRoot) strays(t *testing.T) []string {
	t.Helper()
	known := append(crashData(w.files), crashRecord)
	var bad []string
	for _, e := range repotest.ListOrNone(t, w.root, "") {
		if !e.Dir && !slices.Contains(known, e.Path) {
			bad = append(bad, fmt.Sprintf("%s is in the root and the plan names no such file", filepath.FromSlash(e.Path)))
		}
	}
	return bad
}
