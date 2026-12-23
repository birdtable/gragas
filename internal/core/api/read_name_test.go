package coreapi_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// readName is the name of the run of a read of lint-a at the world's clock,
// which stands still, so two such reads are named alike.
func readName(r *waitRow) string {
	return fmt.Sprintf("read-%d-%s", r.w.Ports().Clock.Now().UnixNano(), digest.Hex([]byte("lint-a"))[:8])
}

// holdNames begins and ends a run under name and under name-2 up to name-n.
func holdNames(t *testing.T, r *waitRow, name string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		id := name
		if i > 1 {
			id = fmt.Sprintf("%s-%d", name, i)
		}
		if err := beginRead(t, r.w.World, r.l.Root, id).Done(); err != nil {
			t.Fatal(err)
		}
	}
}

func doneRuns(t *testing.T, r *waitRow) []string {
	t.Helper()
	runs, err := r.w.Ports().FileJournal.Runs(r.l.Root)
	if err != nil {
		t.Fatal(err)
	}
	var done []string
	for _, run := range runs {
		if run.Outcome == "done" {
			done = append(done, run.ID)
		}
	}
	slices.Sort(done)
	return done
}

// TestAReadWhoseNameIsHeldTakesTheNext: a run is named by the clock and the
// tool, so a read begun in the same step of the clock as one the journal holds
// takes the name with -2.
func TestAReadWhoseNameIsHeldTakesTheNext(t *testing.T) {
	t.Parallel()
	r := newWaitRow(t)
	for range 2 {
		if why := r.why(t); why != "" {
			t.Fatalf("lint-a was not read: %s", why)
		}
	}
	name := readName(r)
	if got, want := doneRuns(t, r), []string{name, name + "-2"}; !slices.Equal(got, want) {
		t.Errorf("runs done %v, want %v", got, want)
	}
}

// TestAReadWaitsForALiveReadOfItsOwnName: the read in the way has the name the
// waiting one would take; it waits for its end and then takes the next.
func TestAReadWaitsForALiveReadOfItsOwnName(t *testing.T) {
	t.Parallel()
	r := newWaitRow(t)
	name := readName(r)
	r.w.HoldLock(r.l.Root, model.RootLock, 1794132000)
	ch := beginRead(t, r.w.World, r.l.Root, name)
	r.before = func(n int) {
		if n == 3 {
			if err := ch.Done(); err != nil {
				t.Error(err)
			}
			r.w.FreeLock(r.l.Root, model.RootLock)
		}
	}
	if why := r.why(t); why != "" {
		t.Fatalf("lint-a was not read: %s", why)
	}
	if got, want := doneRuns(t, r), []string{name, name + "-2"}; !slices.Equal(got, want) {
		t.Errorf("runs done %v, want %v", got, want)
	}
}

// TestAReadTriesNineNames: the ninth name is the last, and with all nine held
// the read ends as it does for any run it cannot journal.
func TestAReadTriesNineNames(t *testing.T) {
	t.Parallel()
	for held, read := range map[int]bool{8: true, 9: false} {
		r := newWaitRow(t)
		name := readName(r)
		holdNames(t, r, name, held)
		why := r.why(t)
		if read && (why != "" || !slices.Contains(doneRuns(t, r), name+"-9")) {
			t.Errorf("%d held: %q, runs done %v, want a read under %s-9", held, why, doneRuns(t, r), name)
		}
		if !read && (!strings.Contains(why, "the read of lint-a could not be journalled: ") || r.begins != 9) {
			t.Errorf("%d held: %q after %d begins, want the refusal after nine", held, why, r.begins)
		}
	}
}

// failing is a journal whose Begin fails for another reason than a held name.
type failing struct {
	port.FileJournal
	n *int
}

func (f failing) Begin(model.Root, string, []byte) (port.FileChange, error) {
	*f.n++
	return nil, errors.New("the record cannot be written")
}

// TestAReadThatCannotBeJournalledIsNotTriedAgain: only a held name takes the
// next one.
func TestAReadThatCannotBeJournalledIsNotTriedAgain(t *testing.T) {
	t.Parallel()
	r := newWaitRow(t)
	n := 0
	r.a.Plugins.FileJournal = failing{r.a.Plugins.FileJournal, &n}
	if why := r.why(t); why == "" || n != 1 {
		t.Errorf("why %q after %d begins, want one begin and a reason", why, n)
	}
}
