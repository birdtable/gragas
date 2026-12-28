package plugin

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// opMemoryCopy and opMemoryFill are past the 0xfc prefix.
const (
	opMemoryCopy = 10
	opMemoryFill = 11
)

// bulky is a command whose _start does n full-size fills or copies of its
// memory, one after another.
func bulky(o byte, n int) mod {
	var body [][]byte
	for range n {
		if o == opMemoryFill {
			body = append(body, i32c(0), i32c(1), i32c(MemoryLimit), []byte{opMisc, opMemoryFill, 0})
		} else {
			body = append(body, i32c(0), i32c(1), i32c(MemoryLimit-1), []byte{opMisc, opMemoryCopy, 0, 0})
		}
	}
	return wasiMod(MemoryLimit/pageSize, code(body...))
}

// TestABodyIsHeldToBulkLimit: each instruction BulkLimit counts is refused
// past it and admitted at it.
func TestABodyIsHeldToBulkLimit(t *testing.T) {
	t.Parallel()
	for op, immediates := range map[byte][]byte{8: {0, 0}, opMemoryCopy: {0, 0}, opMemoryFill: {0}, 12: {0, 0}, 14: {0, 0}, 17: {0}} {
		for _, n := range []int{BulkLimit, BulkLimit + 1} {
			var body [][]byte
			for range n {
				body = append(body, i32c(0), i32c(0), i32c(0), []byte{opMisc, op}, immediates)
			}
			_, err := withinFrameLimit(wasiMod(1, code(body...)).bytes(), FrameLimit)
			if refused := errors.Is(err, port.ErrModule); refused != (n > BulkLimit) || (!refused && err != nil) {
				t.Errorf("0xfc %d, %d of them = %v; want refused past %d alone", op, n, err, BulkLimit)
			}
		}
	}
}

// unwinding is a command whose f calls itself depth deep and does fills
// full-size fills after each call has returned. The deepest f does none, so the
// first return comes before the first fill.
func unwinding(depth int32, fills int) mod {
	const f = startFn + 1
	m := wasiMod(MemoryLimit/pageSize, code(i32c(depth), op(opCall, f)))
	body := [][]byte{op(opLocalGet, 0), op(opIf, blockEmpty), op(opLocalGet, 0), i32c(1), op(opI32Sub), op(opCall, f)}
	for range fills {
		body = append(body, i32c(0), i32c(1), i32c(MemoryLimit), []byte{opMisc, opMemoryFill, 0})
	}
	body = append(body, op(opEnd))
	m.funcs = append(m.funcs, fn{typ: 1, body: code(body...)})
	return m
}

// returnsPastClose holds the first return of a call until the call's module is
// closed, and counts the returns after that one. Its counts are the call's
// alone, and are read once the call has ended.
type returnsPastClose struct {
	held bool
	past int
}

func (r *returnsPastClose) NewFunctionListener(api.FunctionDefinition) experimental.FunctionListener {
	return r
}

func (*returnsPastClose) Before(context.Context, api.Module, api.FunctionDefinition, []uint64, experimental.StackIterator) {
}

func (r *returnsPastClose) After(_ context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64) {
	if r.held {
		r.past++
		return
	}
	for !mod.IsClosed() {
		runtime.Gosched()
	}
	r.held = true
}

func (*returnsPastClose) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// runUntilHeld runs cm under a limit of short, and again under twice the limit
// for as long as held says no call was held: the limit covers the instantiation
// too, so on a slow machine it can be over before the listener's function runs,
// and such a call shows nothing. Each call has to end over the time limit, and
// hard is over all of them together. held is read between calls alone.
func runUntilHeld(ctx context.Context, t *testing.T, rt wazero.Runtime, cm wazero.CompiledModule, least int, held func() bool) {
	t.Helper()
	over := time.After(hard)
	for limit := short; !held(); limit *= 2 {
		ended := make(chan error, 1)
		go func() {
			_, err := run(ctx, callsWithin(limit), rt, cm, least, input{})
			ended <- err
		}()
		select {
		case err := <-ended:
			if limitOf(err) != plugin.LimitTime {
				t.Fatalf("a call under a limit of %s = %v; want over the time limit", limit, err)
			}
		case <-over:
			t.Fatalf("%s after the first call none was held and ended, the last under a limit of %s", hard, limit)
		}
	}
}

// TestARecursionsReturnsEndAtTheTimeLimit: a call that fills memory as its
// recursion returns ends at the next return once the time limit has closed its
// module, in both engines. The returns are counted, not timed.
func TestARecursionsReturnsEndAtTheTimeLimit(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		t.Run(md.name, func(t *testing.T) {
			t.Parallel()
			returns := &returnsPastClose{}
			ctx := context.WithValue(context.WithoutCancel(t.Context()), alsoListened{}, experimental.FunctionListenerFactory(returns))
			rt := wazero.NewRuntimeWithConfig(ctx, md.config())
			t.Cleanup(func() { _ = rt.Close(ctx) })
			if err := instantiateWASI(ctx, rt); err != nil {
				t.Fatal(err)
			}
			wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
			cm, least, err := compile(ctx, rt, wasi, unwinding(10, 1).bytes(), shippedCompile(t))
			if err != nil {
				t.Fatal(err)
			}
			runUntilHeld(ctx, t, rt, cm, least, func() bool { return returns.held })
			if returns.past != 0 {
				t.Errorf("%d returns came after the one held until the module was closed; want none", returns.past)
			}
		})
	}
}

// TestBulkInstructionsDoNotOutrunTheTimeLimit: a function of many full-size
// memory fills or copies is refused at Open or ends near the time limit, in both
// engines.
func TestBulkInstructionsDoNotOutrunTheTimeLimit(t *testing.T) {
	t.Parallel()
	const near = 3 * time.Second
	ctx := context.WithoutCancel(t.Context())
	for _, md := range modes() {
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		if err := instantiateWASI(ctx, rt); err != nil {
			t.Fatal(err)
		}
		wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
		for name, o := range map[string]byte{"fill": opMemoryFill, "copy": opMemoryCopy} {
			cm, least, err := compile(ctx, rt, wasi, bulky(o, 600).bytes(), shippedCompile(t))
			if errors.Is(err, port.ErrModule) {
				t.Logf("%s, %s: refused: %v", md.name, name, err)
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() {
				_, err := run(ctx, callsWithin(short), rt, cm, least, input{})
				ended <- err
			}()
			select {
			case err := <-ended:
				if limitOf(err) != plugin.LimitTime {
					t.Errorf("%s, 600 full-size %s under a limit of %s = %v; want over the time limit", md.name, name, short, err)
				}
			case <-time.After(near):
				t.Fatalf("%s, 600 full-size %s had not ended %s into a limit of %s; want it refused or ended near the limit", md.name, name, near, short)
			}
		}
	}
}

// drawing is a command whose _start calls random_get n times for one byte and
// adds 1 to the byte at 0 after each call that came back.
func drawing(n int) mod {
	var body [][]byte
	for range n {
		body = append(body, i32c(1), i32c(1), op(opCall, startFn), []byte{opDrop},
			i32c(0), i32c(0), memArg(opI32Load8, 0, 0), i32c(1), op(opI32Add), memArg(opI32Store8, 0, 0))
	}
	m := wasiMod(1, code(body...))
	m.imports = append(m.imports, wasiImport{module: "wasi_snapshot_preview1", name: "random_get", typ: len(m.types)})
	m.types = append(m.types, fnType{params: []byte{i32, i32}, results: []byte{i32}})
	m.exports[0].index++
	return m
}

// startsClosed holds _start at its entry until its module is closed, and keeps
// a view of the first byte of the module's memory, which outlives the call.
type startsClosed struct{ count []byte }

func (s *startsClosed) NewFunctionListener(api.FunctionDefinition) experimental.FunctionListener {
	return s
}

func (s *startsClosed) Before(_ context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	s.count, _ = mod.Memory().Read(0, 1)
	for !mod.IsClosed() {
		runtime.Gosched()
	}
}

func (*startsClosed) After(context.Context, api.Module, api.FunctionDefinition, []uint64) {}

func (*startsClosed) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// TestHostCallsDoNotOutrunTheTimeLimit: a function that calls WASI ends at its
// next call once the time limit has closed its module, in both engines. The
// calls that came back are counted, not timed.
func TestHostCallsDoNotOutrunTheTimeLimit(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		t.Run(md.name, func(t *testing.T) {
			t.Parallel()
			start := &startsClosed{}
			ctx := context.WithValue(context.WithoutCancel(t.Context()), alsoListened{}, experimental.FunctionListenerFactory(start))
			rt := wazero.NewRuntimeWithConfig(ctx, md.config())
			t.Cleanup(func() { _ = rt.Close(ctx) })
			if err := instantiateWASI(ctx, rt); err != nil {
				t.Fatal(err)
			}
			wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
			cm, least, err := compile(ctx, rt, wasi, drawing(10).bytes(), shippedCompile(t))
			if err != nil {
				t.Fatal(err)
			}
			runUntilHeld(ctx, t, rt, cm, least, func() bool { return len(start.count) == 1 })
			if start.count[0] != 0 {
				t.Errorf("%d calls of random_get came back in a closed module; want none", start.count[0])
			}
		})
	}
}
