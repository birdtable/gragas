package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-sql/query"

	"github.com/birdtable/gragas/internal/port"
)

// The caps of a rulebook's queries, each held at its value. New hands go-sql
// the five, and TestNewLoadsEveryCapAtItsValue holds what it hands at the
// values themselves, so a cap lowered or raised, in its constant or in
// limits, fails it. The rows are also crossed at their value, by one row, and
// the bytes by one byte, each under a longer time (unhurried), so that the cap
// is what ends the query. The time is crossed at its value, by a query with no
// end (TestAQueryPastALimitIsRefusedAndTheNextIsAnswered). The memory and the
// threads are DuckDB settings: each reads back as the cap, and a SET that would
// raise it by one is refused by go-sql's one-SELECT check (port.ErrNotSelect),
// not by the cap, and leaves it as it was.

// unhurriedTime is the time of a test that is not about time: the opening of a
// file runs under it as each query does, and a slow machine ends neither.
const unhurriedTime = 2 * time.Minute

// unhurried is a rulebook under the limits New loads with but for the time,
// which is long enough that a slow machine meets the row or the byte cap first.
func unhurried(t *testing.T) port.Rulebook {
	t.Helper()
	l := limits()
	l.Timeout = unhurriedTime
	rb, err := newStore(nil, nil, l).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	return rb
}

// outOfTime says whether the time limit ended a query with err, which the
// text of err does not say.
func outOfTime(err error) string {
	return fmt.Sprintf("out of time: %t", errors.Is(err, context.DeadlineExceeded))
}

// setting is DuckDB's setting name as rb answers it.
func setting(t *testing.T, rb port.Rulebook, name string) any {
	t.Helper()
	got, err := rb.Select(t.Context(), "SELECT current_setting(?)", name)
	if err != nil || len(got.Rows) != 1 || len(got.Rows[0]) != 1 {
		t.Fatalf("the setting %s = %v, %v", name, got.Rows, err)
	}
	return got.Rows[0][0]
}

// bytesOf is a size as DuckDB prints it, such as "512.0 MiB", in bytes, and
// the unit it is printed in. DuckDB prints a tenth of the unit, so the bytes
// are the size to within a twentieth of the unit.
func bytesOf(t *testing.T, v any) (n, unit float64) {
	t.Helper()
	units := map[string]float64{
		"bytes": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "TiB": 1 << 40,
		"KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12,
	}
	s, _ := v.(string)
	num, name, _ := strings.Cut(s, " ")
	f, err := strconv.ParseFloat(num, 64)
	unit, ok := units[name]
	if err != nil || !ok {
		t.Fatalf("a size DuckDB prints as %v (%T)", v, v)
	}
	return f * unit, unit
}

// memoryLimit fails the test when DuckDB's memory_limit, read from rb, is not
// maxMemory.
func memoryLimit(t *testing.T, rb port.Rulebook, when string) {
	t.Helper()
	got := setting(t, rb, "memory_limit")
	if n, unit := bytesOf(t, got); math.Abs(n-maxMemory) > unit/20 {
		t.Fatalf("memory_limit %s = %v, want %d bytes", when, got, maxMemory)
	}
}

// boundary: maxTime
// boundary: maxOpenTime
func TestNewLoadsEveryCapAtItsValue(t *testing.T) {
	t.Parallel()
	want := query.Limits{Rows: 100_000, Bytes: 64 << 20, Timeout: 10 * time.Second, OpenTimeout: 60 * time.Second, Memory: 512 << 20, Threads: 2}
	if got := New(nil, nil).(adapter).limits; got != want {
		t.Fatalf("the limits New loads with = %+v, want %+v", got, want)
	}
}

// boundary: maxRows
func TestAnAnswerOfMaxRowsIsWholeAndOneMoreIsRefused(t *testing.T) {
	t.Parallel()
	rb := unhurried(t)
	got, err := rb.Select(t.Context(), "SELECT * FROM range(?)", maxRows)
	if err != nil || len(got.Rows) != maxRows {
		t.Fatalf("an answer at the row cap = %d rows, %v (%s); want %d", len(got.Rows), err, outOfTime(err), maxRows)
	}
	got, err = rb.Select(t.Context(), "SELECT * FROM range(?)", maxRows+1)
	if !errors.Is(err, query.ErrTooManyRows) {
		t.Fatalf("an answer one past the row cap = %d rows, %v (%s); want %v", len(got.Rows), err, outOfTime(err), query.ErrTooManyRows)
	}
}

// boundary: maxBytes
func TestAnAnswerOfMaxBytesIsWholeAndOneMoreIsRefused(t *testing.T) {
	t.Parallel()
	rb := unhurried(t)
	// go-sql counts 8 for a value and the length of its text: one text of
	// maxBytes-8 bytes is an answer of maxBytes.
	got, err := rb.Select(t.Context(), "SELECT repeat('x', ?)", maxBytes-8)
	if err != nil || len(got.Rows) != 1 || len(got.Rows[0]) != 1 || len(fmt.Sprint(got.Rows[0][0])) != maxBytes-8 {
		t.Fatalf("an answer at the byte cap = %d rows, %v (%s); want one text of %d bytes", len(got.Rows), err, outOfTime(err), maxBytes-8)
	}
	got, err = rb.Select(t.Context(), "SELECT repeat('x', ?)", maxBytes-7)
	if !errors.Is(err, query.ErrTooManyBytes) {
		t.Fatalf("an answer one byte past the byte cap = %d rows, %v (%s); want %v", len(got.Rows), err, outOfTime(err), query.ErrTooManyBytes)
	}
}

// boundary: maxMemory
func TestTheMemoryLimitIsMaxMemoryAndCannotBeRaised(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	memoryLimit(t, rb, "as loaded")
	refused(t, rb.(*rulebook), "SET memory_limit = '"+strconv.Itoa(maxMemory+1)+"B'", port.ErrNotSelect)
	memoryLimit(t, rb, "after the refusal")
}

// boundary: maxThreads
func TestTheThreadsAreMaxThreadsAndCannotBeRaised(t *testing.T) {
	t.Parallel()
	rb := loaded(t)
	if got := setting(t, rb, "threads"); got != int64(maxThreads) {
		t.Fatalf("threads = %v (%T), want %d", got, got, maxThreads)
	}
	refused(t, rb.(*rulebook), "SET threads = "+strconv.Itoa(maxThreads+1), port.ErrNotSelect)
	if got := setting(t, rb, "threads"); got != int64(maxThreads) {
		t.Fatalf("threads after the refusal = %v, want %d", got, maxThreads)
	}
}
