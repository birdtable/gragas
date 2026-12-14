package plugin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// hostileRef is the ref of the plugin that tries to break a limit, installed
// beside standin in one host.
func hostileRef() model.PluginRef { return model.PluginRef{Name: "hostile", Version: "1.0.0"} }

// spinning is a command that loops forever and never yields.
func spinning() mod {
	return wasiMod(1, code(op(opLoop, blockEmpty), op(opBr, 0), op(opEnd)))
}

// beside is one host over standin, which echoes, and hostile, whose module is
// m, both opened, so both are compiled in the host's one runtime. The host's
// calls run within limit, its Config.TimeLimit: zero is the product's. A
// non-nil at watches hostile's start.
func beside(t *testing.T, m mod, limit time.Duration, at *atStart) (echoing, hostile port.Plugin) {
	t.Helper()
	r := newRigWithin(t, manifestOf(t, echo().bytes()), echo().bytes(), []string{}, limit)
	r.bundles.Put(root, hostileRef(), manifestOf(t, m.bytes(), `"name": "standin"`, `"name": "hostile"`), m.bytes())
	echoing, err := r.open(t)
	if err != nil {
		t.Fatal(err)
	}
	compiling := t.Context()
	if at != nil {
		compiling = at.on(compiling)
	}
	hostile, err = r.host.Open(compiling, root, hostileRef())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hostile.Close() })
	return echoing, hostile
}

// ending is a call of p's Entries under ctx, started at once: done is closed
// when it ends, with err set.
type ending struct {
	done chan struct{}
	err  error
}

func callAway(ctx context.Context, p port.Plugin) *ending {
	e := &ending{done: make(chan struct{})}
	go func() {
		defer close(e.done)
		_, e.err = p.Entries(ctx, plugin.EntriesRequest{})
	}()
	return e
}

// wait is e once it ended, or a failure of the row when it has not ended by
// limit, so a call that never ends turns the row red instead of hanging it.
func (e *ending) wait(t *testing.T, limit time.Duration, what string) *ending {
	t.Helper()
	select {
	case <-e.done:
		return e
	case <-time.After(limit):
		t.Fatalf("%s had not ended after %s", what, limit)
		return nil
	}
}

// TestC24AnEndlessLoopEndsWithinTheTimeLimit (C24): a plugin that loops
// forever runs under a deadline TimeLimit from its call (atStart.heldTo), ends
// over the time limit, and gragas goes on: a call of another plugin of the
// same host, made while the loop's call is held at its module's start,
// answers as usual, and only then is the loop let run. Once it has ended, the
// next call of each plugin answers as usual: the other's answer, and the
// loop's own limit again. No caller sets a deadline and no row waits a set
// time, so the load of the machine decides nothing: a call that never ends is
// red at the test binary's timeout. Planted red: a time limit 2 s longer
// starts the loop under a deadline past the bracket; a runtime that does not
// close a module when its context ends never ends the loop; a host that runs
// one call at a time never answers the other call while the loop's is held.
// Its host keeps the product's TimeLimit, which is what the row proves.
func TestC24AnEndlessLoopEndsWithinTheTimeLimit(t *testing.T) {
	t.Parallel()
	at := watchStart(TimeLimit)
	at.hold = make(chan struct{})
	echoing, hostile := beside(t, spinning(), 0, at)
	limitAtCall := limitFrom(t.Context(), TimeLimit)
	loop := callAway(t.Context(), hostile)
	select {
	case <-at.started:
	case <-loop.done:
		t.Fatalf("an endless loop ended without starting its module: %v", loop.err)
	}
	meanwhile := callAway(t.Context(), echoing)
	<-meanwhile.done
	close(at.hold)
	if meanwhile.err != nil {
		t.Errorf("a call made while the hostile call ran = %v; want it to answer as usual", meanwhile.err)
	}
	<-loop.done
	if limitOf(loop.err) != plugin.LimitTime {
		t.Errorf("an endless loop = %v; want over the time limit of %s", loop.err, TimeLimit)
	}
	at.heldTo(t, "an endless loop", limitAtCall)
	if _, err := echoing.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
		t.Errorf("the call after an endless loop = %v; want it to answer as usual", err)
	}
	if _, err := hostile.Entries(t.Context(), plugin.EntriesRequest{}); limitOf(err) != plugin.LimitTime {
		t.Errorf("the loop's next call = %v; want over the time limit again", err)
	}
}

// TestC24AnAllocationLoopEndsAtTheMemoryLimit (C24): a plugin
// that grows its memory a page at a time, without end, ends over the memory
// limit at the first page past MemoryLimit, and gragas goes on. A call of
// another plugin of the same host, made as the grow starts, answers as usual
// (the grow is over in a fraction of a second, so the endless loop's row is
// the one that holds two calls at once).
// Once it has ended, the next call of each plugin answers as usual: the
// other's answer, and the grow's own limit again. Its host's calls run within
// growTime, not TimeLimit, so the row is judged by memory. Planted red: a
// runtime with no allocator lets the grow hold the page past the limit and
// exit 0.
func TestC24AnAllocationLoopEndsAtTheMemoryLimit(t *testing.T) {
	t.Parallel()
	echoing, hostile := beside(t, growingStep(), growTime, nil)
	grow := callAway(t.Context(), hostile)
	meanwhile := callAway(t.Context(), echoing).wait(t, growTime, "a call made at the same moment")
	if meanwhile.err != nil {
		t.Errorf("a call made while the grow ran = %v; want it to answer as usual", meanwhile.err)
	}
	grow.wait(t, growTime+time.Second, "an allocation loop")
	over := func(err error) bool {
		le, ok := errors.AsType[*plugin.LimitError](err)
		return ok && le.What == plugin.LimitMemory && le.Size == pastPages*pageSize && le.Cap == MemoryLimit
	}
	if !over(grow.err) {
		t.Errorf("an allocation loop = %v; want over the memory limit, %d over %d", grow.err, pastPages*pageSize, MemoryLimit)
	}
	if _, err := echoing.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
		t.Errorf("the call after an allocation loop = %v; want it to answer as usual", err)
	}
	if _, err := hostile.Entries(t.Context(), plugin.EntriesRequest{}); !over(err) {
		t.Errorf("the grow's next call = %v; want over the memory limit again", err)
	}
}
