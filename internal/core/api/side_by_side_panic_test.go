package coreapi

import (
	"strings"
	"sync/atomic"
	"testing"
)

// TestAJobsPanicReachesTheCallerOnceEveryJobHasEnded: a panic of a job is
// raised on the caller's goroutine, after the other jobs have ended, and of
// two the first by index is told, with its stack.
// Risk: a panic on a job's goroutine ends the process past the one recover,
// with no --json answer and the run record left open.
func TestAJobsPanicReachesTheCallerOnceEveryJobHasEnded(t *testing.T) {
	t.Parallel()
	var ended atomic.Int32
	got := func() (v any) {
		defer func() { v = recover() }()
		sideBySide(6, func(i int) {
			defer ended.Add(1)
			if i == 1 || i == 4 {
				panic([]string{1: "first", 4: "second"}[i])
			}
		})
		return nil
	}()
	p, ok := got.(*jobPanic)
	if !ok {
		t.Fatalf("recovered %v, want a job's panic", got)
	}
	if n := ended.Load(); n != 6 {
		t.Errorf("%d of 6 jobs had ended", n)
	}
	if s := p.String(); p.value != "first" || !strings.Contains(s, "side_by_side_panic_test.go") {
		t.Errorf("told %q, want the first by index with its stack", s)
	}
}
