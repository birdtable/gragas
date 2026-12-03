package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestAMissedLogWaitLosesNoLineOfTheRecord: a wait for the log lock that
// runs out at the first change, or at every line between the opening and the
// close, leaves the closed record as an unhindered run's: every change in its
// order and the ending, and nothing said. Risk: a record that does not hold
// a write the run made (cli.commands.3).
func TestAMissedLogWaitLosesNoLineOfTheRecord(t *testing.T) {
	t.Parallel()
	whole := world(t)
	if code, sc, _ := cacheRun(t.Context(), t, whole, nil, "--apply"); code != exit.Done || len(whole.Runs) != 1 {
		t.Fatalf("the unhindered run: exit %d, said:\n%s", code, sc.output())
	}
	want := whole.Runs[0]
	if len(want.Changes) == 0 {
		t.Fatalf("the unhindered run's record = %+v: no change to miss", want)
	}
	// Begin is the first wait, then each change one more.
	last := 1 + len(want.Changes)
	for _, c := range []struct {
		name     string
		from, to int
	}{
		{"the first change", 2, 2},
		{"every line between the opening and the close", 2, last},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := world(t)
			code, sc, _ := cacheRun(t.Context(), t, f, func(p *Process) { p.World.Lock = &failingLogWait{from: c.from, to: c.to} }, "--apply")
			said := sc.output() + strings.Join(sc.diag.Said, "\n")
			if code != exit.Done || len(f.Runs) != 1 {
				t.Fatalf("exit %d, runs %d, said:\n%s", code, len(f.Runs), said)
			}
			r := f.Runs[0]
			if !slices.Equal(r.Changes, want.Changes) || r.Code != exit.Done || r.Word != want.Word {
				t.Errorf("record = %+v, want the unhindered run's %+v", r, want)
			}
			if strings.Contains(said, "not written to") {
				t.Errorf("a line is said lost, and none was:\n%s", said)
			}
		})
	}
}

// TestALogWaitThatNeverEndsIsSaid: a run whose waits fail from the opening
// line on writes with no record, and one whose waits fail from the first
// change on keeps the lines to the end; each says so and ends done. Risk: a
// record with a hole in it that nobody is told of.
func TestALogWaitThatNeverEndsIsSaid(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		from, runs int
		say        string
	}{
		{"from the opening line", 1, 0, "this run has no record"},
		{"from the first change", 2, 1, "lines of this run's record were not written to"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := world(t)
			code, sc, _ := cacheRun(t.Context(), t, f, func(p *Process) { p.World.Lock = &failingLogWait{from: c.from, to: 1 << 30} }, "--apply")
			said := sc.output() + strings.Join(sc.diag.Said, "\n")
			if code != exit.Done || len(f.Runs) != c.runs || !strings.Contains(said, c.say) {
				t.Errorf("exit %d, runs %d, want done, %d runs and %q said:\n%s", code, len(f.Runs), c.runs, c.say, said)
			}
		})
	}
}
