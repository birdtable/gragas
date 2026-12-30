package coreapi

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// readyRunner is a step runner whose Ready answers round, at and err.
type readyRunner struct {
	port.StepRunner
	round port.Readied
	at    int
	err   error
}

func (r readyRunner) Ready(context.Context, int, []plugin.Step) (port.Readied, int, error) {
	return r.round, r.at, r.err
}

// heldRound is a round whose Start of step i waits until as many steps have
// started as sideBySide runs at once, and panics at panics.
type heldRound struct {
	left   *atomic.Int32
	all    chan struct{}
	errs   []error
	panics int
	ended  *[][]error
}

func (h heldRound) Start(_ context.Context, i int) (plugin.Result, error) {
	if h.left.Add(-1) == 0 {
		close(h.all)
	}
	<-h.all
	if i == h.panics {
		panic("a step's own")
	}
	return plugin.Result{Step: i}, h.errs[i]
}

func (h heldRound) End(errs []error) (int, error) {
	*h.ended = append(*h.ended, errs)
	for i, err := range errs {
		if err != nil {
			return i, err
		}
	}
	return 0, nil
}

func roundOf(errs []error, panics int) (heldRound, *[][]error) {
	h := heldRound{left: &atomic.Int32{}, all: make(chan struct{}), errs: errs, panics: panics, ended: new([][]error)}
	h.left.Store(int32(min(len(errs), mostAtOnce, runtime.GOMAXPROCS(0))))
	return h, h.ended
}

// TestARoundsStepsAreStartedAtOnceAndAllWaitedFor: the results in the plan's
// order, the round ended once, and ended too where a step panics.
func TestARoundsStepsAreStartedAtOnceAndAllWaitedFor(t *testing.T) {
	t.Parallel()
	steps := make([]plugin.Step, 3)
	h, ended := roundOf(make([]error, 3), -1)
	got, _, ok, err := together{steps: readyRunner{round: h}}.Together(t.Context(), 0, steps)
	if !ok || err != nil || len(got) != 3 || got[2].Step != 2 || len(*ended) != 1 {
		t.Errorf("%+v, %v, %v, ended %d times", got, ok, err, len(*ended))
	}
	fault := errors.New("the step could not be run")
	h, ended = roundOf([]error{nil, fault, nil}, -1)
	got, at, _, err := together{steps: readyRunner{round: h}}.Together(t.Context(), 0, steps)
	if got != nil || at != 1 || !errors.Is(err, fault) || len(*ended) != 1 {
		t.Errorf("%+v at %d, %v, ended %d times", got, at, err, len(*ended))
	}
	h, ended = roundOf(make([]error, 3), 1)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the step's panic did not go on")
			}
		}()
		_, _, _, _ = together{steps: readyRunner{round: h}}.Together(t.Context(), 0, steps)
	}()
	if len(*ended) != 1 {
		t.Errorf("ended %d times after a panic", len(*ended))
	}
}

// TestARoundThatCannotGoSideBySideIsLeftToRunInOrder, and a fault of the
// readying is the round's, at its step.
func TestARoundThatCannotGoSideBySideIsLeftToRunInOrder(t *testing.T) {
	t.Parallel()
	if _, _, ok, err := (together{steps: readyRunner{}}).Together(t.Context(), 0, nil); ok || err != nil {
		t.Errorf("ok %v, %v; want neither", ok, err)
	}
	fault := errors.New("cannot be placed")
	if _, at, ok, err := (together{steps: readyRunner{at: 2, err: fault}}).Together(t.Context(), 0, nil); ok || at != 2 || !errors.Is(err, fault) {
		t.Errorf("ok %v at %d, %v", ok, at, err)
	}
}
