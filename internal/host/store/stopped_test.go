package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// endless is a query no limit of rows or memory ends.
const endless = "SELECT sum(hash(range)) FROM range(1000000000000000)"

// limited is a rulebook of the test tables whose queries may run for d.
func limited(t *testing.T, d time.Duration) *rulebook {
	t.Helper()
	limit := testLimits()
	limit.Timeout = d
	rb, err := newStore(nil, nil, limit).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	return rb.(*rulebook)
}

// A query its own time limit ended says so, with the limit, in words.
func TestAQueryPastItsTimeLimitSaysSoInWords(t *testing.T) {
	t.Parallel()
	_, err := limited(t, 500*time.Millisecond).Select(t.Context(), endless)
	const want = "the query ran longer than a query may (500ms); ask for less"
	s, ok := errors.AsType[*model.QueryStopped](err)
	if !ok || s.Why != want || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Select error = %v, want %q that matches the deadline", err, want)
	}
}

// A run the caller ended, by its own deadline or by a cancel, is not called
// the query's time, nor a query that was stopped.
func TestAQueryItsCallerEndedIsNotCalledOutOfTime(t *testing.T) {
	t.Parallel()
	rb := limited(t, maxTime)
	deadline, done := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer done()
	cancelled, cancel := context.WithCancel(t.Context())
	defer time.AfterFunc(500*time.Millisecond, cancel).Stop()
	for want, ctx := range map[error]context.Context{context.DeadlineExceeded: deadline, context.Canceled: cancelled} {
		_, err := rb.Select(ctx, endless)
		if s, ok := errors.AsType[*model.QueryStopped](err); ok || !errors.Is(err, want) {
			t.Errorf("Select error = %v (stopped %v), want the caller's %v", err, s, want)
		}
	}
}
