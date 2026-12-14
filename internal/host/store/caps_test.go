package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"github.com/birdtable/go-sql/query"

	"github.com/birdtable/gragas/internal/port"
)

// The caps of a rulebook's queries, each held at its own value through New,
// which is what the product loads with. The rows are passed exactly. The time
// is passed by a query with no end, on a context with no deadline of its own,
// so the refusal is the store's own bound and no clock is read. The memory and
// the threads are DuckDB settings: each reads as the cap, and a statement that
// would raise it by one is refused and leaves it as it was. A query past the
// memory setting is refused under testLimits, by the same runner.

// setting is DuckDB's setting name as rb answers it.
func setting(t *testing.T, rb port.Rulebook, name string) any {
	t.Helper()
	got, err := rb.Select(t.Context(), "SELECT current_setting(?)", name)
	if err != nil || len(got.Rows) != 1 || len(got.Rows[0]) != 1 {
		t.Fatalf("the setting %s = %v, %v", name, got.Rows, err)
	}
	return got.Rows[0][0]
}

// boundary: maxRows
func TestAnAnswerOfMaxRowsIsWholeAndOneMoreIsRefused(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	got, err := rb.Select(t.Context(), "SELECT * FROM range(?)", maxRows)
	if err != nil || len(got.Rows) != maxRows {
		t.Fatalf("an answer at the row cap = %d rows, %v; want %d", len(got.Rows), err, maxRows)
	}
	got, err = rb.Select(t.Context(), "SELECT * FROM range(?)", maxRows+1)
	if !errors.Is(err, query.ErrTooManyRows) {
		t.Fatalf("an answer one past the row cap = %d rows, %v; want %v", len(got.Rows), err, query.ErrTooManyRows)
	}
}

// boundary: maxTime
func TestAQueryPastMaxTimeIsRefusedByTheStoresOwnBound(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	ctx := t.Context()
	if _, ok := ctx.Deadline(); ok {
		t.Fatal("the test's context has a deadline, so a refusal would not be the store's")
	}
	refused(t, rb.(*rulebook), "SELECT sum(hash(range)) FROM range(1000000000000000)", context.DeadlineExceeded)
	if ctx.Err() != nil {
		t.Fatalf("the caller's context ended: %v", ctx.Err())
	}
	got, err := rb.Select(ctx, "SELECT count(*) FROM range(1000)")
	if err != nil || len(got.Rows) != 1 {
		t.Fatalf("a query inside the time cap after the refusal = %v, %v", got.Rows, err)
	}
}

// boundary: maxMemory
func TestTheMemoryLimitIsMaxMemoryAndCannotBeRaised(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	want := fmt.Sprintf("%.1f MiB", float64(maxMemory)/(1<<20))
	if got := setting(t, rb, "memory_limit"); got != want {
		t.Fatalf("memory_limit = %v, want %s", got, want)
	}
	refused(t, rb.(*rulebook), "SET memory_limit = '"+strconv.Itoa(maxMemory+1)+"B'", nil)
	if got := setting(t, rb, "memory_limit"); got != want {
		t.Fatalf("memory_limit after the refusal = %v, want %s", got, want)
	}
}

// boundary: maxThreads
func TestTheThreadsAreMaxThreadsAndCannotBeRaised(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	if got := setting(t, rb, "threads"); got != int64(maxThreads) {
		t.Fatalf("threads = %v (%T), want %d", got, got, maxThreads)
	}
	refused(t, rb.(*rulebook), "SET threads = "+strconv.Itoa(maxThreads+1), nil)
	if got := setting(t, rb, "threads"); got != int64(maxThreads) {
		t.Fatalf("threads after the refusal = %v, want %d", got, maxThreads)
	}
}
