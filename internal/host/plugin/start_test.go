package plugin

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// atStart is a wazero function listener on a module's _start, set through the
// context the module is compiled under (on). The time rows read through it
// what no clock of theirs could tell them for certain under load. At the
// first start it records the deadline of the context the call runs the module
// under, and the deadline limit would have from that moment, made as within
// makes a call's. It then closes started and, when hold is set, holds the
// call there until hold is closed, so a row knows the call runs without
// waiting for it to. Later starts pass through.
//
// wazero caches a compiled module in its runtime under its bytes and whether
// a listener is set, not which one, so a second compile of the same bytes in
// one runtime answers the first's listener: a row gives each watched module a
// runtime, or a host, of its own.
type atStart struct {
	limit   time.Duration
	hold    chan struct{}
	started chan struct{}
	once    sync.Once

	deadline, limitAtStart time.Time
	set                    bool
}

// watchStart is an atStart of a call held to limit.
func watchStart(limit time.Duration) *atStart {
	return &atStart{limit: limit, started: make(chan struct{})}
}

// on is ctx with a set on the modules compiled under it.
func (a *atStart) on(ctx context.Context) context.Context {
	return context.WithValue(ctx, alsoListened{}, experimental.FunctionListenerFactory(a))
}

func (a *atStart) NewFunctionListener(def api.FunctionDefinition) experimental.FunctionListener {
	if !slices.Contains(def.ExportNames(), "_start") {
		return nil
	}
	return a
}

func (a *atStart) Before(ctx context.Context, _ api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	a.once.Do(func() {
		a.deadline, a.set = ctx.Deadline()
		a.limitAtStart = limitFrom(ctx, a.limit)
		close(a.started)
		if a.hold != nil {
			<-a.hold
		}
	})
}

func (*atStart) After(context.Context, api.Module, api.FunctionDefinition, []uint64) {}

func (*atStart) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// heldTo fails the row unless what started the module under a deadline limit
// from a moment between the making of limitAtCall, limitFrom just before the
// call, and the start: the limit the call runs under, read where the module
// runs, however long the call took to get there or to end. A deadline
// further off is a call held to a longer limit, or to none.
func (a *atStart) heldTo(t *testing.T, what string, limitAtCall time.Time) {
	t.Helper()
	select {
	case <-a.started:
	default:
		t.Fatalf("%s never started the module's _start", what)
	}
	switch {
	case !a.set:
		t.Errorf("%s started the module under no deadline; want the time limit of %s", what, a.limit)
	case a.deadline.Before(limitAtCall) || a.deadline.After(a.limitAtStart):
		t.Errorf("%s started the module under a deadline %s past the time limit of %s from the call, %s past it from the start; want it between them", what, a.deadline.Sub(limitAtCall), a.limit, a.deadline.Sub(a.limitAtStart))
	}
}

// limitFrom is the deadline a context made now with limit has, made as
// within makes a call's: ctx with its own deadline and cancel left off, so
// the clock is read where within reads it, by context.WithTimeout. No row
// reads the clock (arch.ports.1), and the deadline keeps Go's monotonic
// reading, so a step of the wall clock moves none of them.
func limitFrom(ctx context.Context, limit time.Duration) time.Time {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()
	deadline, _ := ctx.Deadline()
	return deadline
}
