package plugin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// The rows of a recursion: each ends at the time limit, and each is red when it
// has not ended by its own bound, hard.
const (
	short = time.Second
	hard  = 20 * time.Second
)

// Opcodes only these rows use.
const (
	opReturnCall = 0x12
	opI32Sub     = 0x6b
)

// wide is a command whose _start calls f(40), and f(n) calls f(n-1) twice.
func wide() mod {
	const f = startFn + 1
	m := wasiMod(1, code(i32c(40), op(opCall, f)))
	again := code(op(opLocalGet, 0), i32c(1), op(opI32Sub), op(opCall, f))
	m.funcs = append(m.funcs, fn{typ: 1, body: code(op(opLocalGet, 0), op(opIf, blockEmpty), again, again, op(opEnd))})
	return m
}

// forty is forty functions, each calling the next twice.
func forty() mod {
	m := wasiMod(1, code(op(opCall, startFn+1)))
	for i := range uint64(40) {
		next := op(opCall, startFn+2+i)
		m.funcs = append(m.funcs, fn{typ: 2, body: code(next, next)})
	}
	m.funcs = append(m.funcs, fn{typ: 2})
	return m
}

// indirect is wide with each call of f made through a table.
func indirect() mod {
	const f = startFn + 1
	m := wasiMod(1, code(i32c(40), op(opCall, f)))
	again := code(op(opLocalGet, 0), i32c(1), op(opI32Sub), i32c(0), op(opCallIndirect, 1, 0))
	m.funcs = append(m.funcs, fn{typ: 1, body: code(op(opLocalGet, 0), op(opIf, blockEmpty), again, again, op(opEnd))})
	m.tables = []limits{{least: 1, most: 1}}
	m.elements = [][]byte{code([]byte{0x00}, i32c(0), []byte{opEnd, 0x01, f})}
	return m
}

func TestARecursionEndsAtTheTimeLimit(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]mod{"wide": wide(), "forty functions": forty(), "through a table": indirect(), "a plain loop": spinning()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, hostile := beside(t, m, short, nil)
			e := callAway(t.Context(), hostile).wait(t, hard, name)
			if limitOf(e.err) != plugin.LimitTime {
				t.Errorf("%s = %v; want over the time limit", name, e.err)
			}
		})
		t.Run(name+", a raw call", func(t *testing.T) {
			t.Parallel()
			wasm := m.bytes()
			r := newRigWithin(t, manifestOf(t, wasm), wasm, []string{}, short)
			tr, err := r.host.Try(t.Context(), plugin.Tool{}, wasm)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tr.Close() })
			ended := make(chan error, 1)
			go func() {
				_, err := tr.Raw(t.Context(), nil)
				ended <- err
			}()
			select {
			case err := <-ended:
				if limitOf(err) != plugin.LimitTime {
					t.Errorf("%s = %v; want over the time limit", name, err)
				}
			case <-time.After(hard):
				t.Fatal("a raw call did not end")
			}
		})
	}
}

// TestTheCallersEndStopsARecursion: the caller's deadline and the caller's
// cancel each end it, as the caller's own end and no limit of the plugin's.
func TestTheCallersEndStopsARecursion(t *testing.T) {
	t.Parallel()
	t.Run("a deadline", func(t *testing.T) {
		t.Parallel()
		_, hostile := beside(t, wide(), 0, nil)
		ctx, cancel := context.WithTimeout(t.Context(), short)
		defer cancel()
		e := callAway(ctx, hostile).wait(t, hard, "a recursion whose caller ended")
		if !errors.Is(e.err, context.DeadlineExceeded) || limitOf(e.err) != "" {
			t.Errorf("the call = %v; want the caller's own end", e.err)
		}
	})
	t.Run("a cancel", func(t *testing.T) {
		t.Parallel()
		at := watchStart(0)
		_, hostile := beside(t, wide(), 0, at)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		recursing := callAway(ctx, hostile)
		select {
		case <-at.started:
		case <-time.After(hard):
			t.Fatal("the recursion did not start")
		}
		cancel()
		e := recursing.wait(t, hard, "a recursion its caller cancelled")
		if !errors.Is(e.err, context.Canceled) || limitOf(e.err) != "" {
			t.Errorf("the call = %v; want the caller's cancel", e.err)
		}
	})
}

// TestATailCallIsRefused: the listener is not asked at a tail call, so a module
// with one must not compile. The same module with a plain call compiles.
func TestATailCallIsRefused(t *testing.T) {
	t.Parallel()
	rt, wasi, err := (&Host{}).runtime(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rt.Close(t.Context()) }()
	calling := func(with byte) []byte { return wasiMod(1, code(op(with, startFn))).bytes() }
	if _, _, err := compile(t.Context(), rt, wasi, calling(opReturnCall), shippedCompile(t)); err == nil {
		t.Error("a module with return_call compiled")
	}
	if _, _, err := compile(t.Context(), rt, wasi, calling(opCall), shippedCompile(t)); err != nil {
		t.Errorf("the same module with a plain call = %v", err)
	}
}

// TestACallersListenerStandsBesideTheStop: a module compiled under a caller's
// listener is still ended in a recursion, and the listener still hears it start.
func TestACallersListenerStandsBesideTheStop(t *testing.T) {
	t.Parallel()
	at := watchStart(short)
	rt, cm, least := compiledUnder(t, at.on(context.WithoutCancel(t.Context())), wide())
	limitAtCall := limitFrom(t.Context(), short)
	ended := make(chan error, 1)
	go func() {
		_, err := run(t.Context(), callsWithin(short), rt, cm, least, input{})
		ended <- err
	}()
	select {
	case err := <-ended:
		if limitOf(err) != plugin.LimitTime {
			t.Errorf("a recursion = %v; want over the time limit", err)
		}
	case <-time.After(hard):
		t.Fatal("a recursion did not end")
	}
	at.heldTo(t, "a recursion", limitAtCall)
}
