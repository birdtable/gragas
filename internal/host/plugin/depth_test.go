package plugin

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/port"
)

// Opcodes only these rows use.
const (
	depthBlock    = 0x02
	depthLoop     = 0x03
	depthBr       = 0x0c
	depthBrIf     = 0x0d
	depthBrTable  = 0x0e
	depthReturn   = 0x0f
	depthLocalTee = 0x22
	depthI32Ne    = 0x47
	depthI32LtS   = 0x48
	depthI32Sub   = 0x6b
	depthI64Add   = 0x7c
	depthI32Wrap  = 0xa7
	depthI64OfI32 = 0xad
)

// deepBy is a command whose call is depth frames at its deepest, _start's one
// among them, and which runs atEnd in the deepest.
func deepBy(depth int32, atEnd []byte) mod {
	const f = startFn + 1
	m := wasiMod(1, code(i32c(depth-2), op(opCall, f)))
	m.funcs = append(m.funcs, fn{typ: 1, body: code(
		op(opLocalGet, 0), op(opIf, blockEmpty),
		op(opLocalGet, 0), i32c(1), op(depthI32Sub), op(opCall, f),
		op(opElse), atEnd, op(opEnd))})
	return m
}

// deepThroughTable is deepBy with each call of f made through a table.
func deepThroughTable(depth int32) mod {
	const f = startFn + 1
	m := wasiMod(1, code(i32c(depth-2), op(opCall, f)))
	m.funcs = append(m.funcs, fn{typ: 1, body: code(
		op(opLocalGet, 0), op(opIf, blockEmpty),
		op(opLocalGet, 0), i32c(1), op(depthI32Sub), i32c(0), op(opCallIndirect, 1, 0),
		op(opEnd))})
	m.tables = []limits{{least: 1, most: 1}}
	m.elements = [][]byte{code([]byte{0x00}, i32c(0), []byte{opEnd, 0x01, f})}
	return m
}

// everyExit is a command that calls, more often than callFrames, one function
// for each way a function is left.
func everyExit(then ...[]byte) mod {
	exits := [][]byte{
		nil,
		op(depthReturn),
		op(depthBr, 0),
		code(i32c(1), op(depthBrIf, 0)),
		code(i32c(0), []byte{depthBrTable, 0x00, 0x00}),
		code(op(depthBlock, blockEmpty), op(depthBr, 1), op(opEnd)),
		code(op(depthBlock, blockEmpty), op(depthReturn), op(opEnd)),
	}
	var calls [][]byte
	for i := range exits {
		calls = append(calls, op(opCall, startFn+1+uint64(i)))
	}
	m := wasiMod(1, code(
		op(depthLoop, blockEmpty), code(calls...),
		op(opLocalGet, 0), i32c(1), op(opI32Add), op(depthLocalTee, 0),
		i32c(callFrames+100), op(depthI32LtS), op(depthBrIf, 0), op(opEnd), code(then...)))
	for _, body := range exits {
		m.funcs = append(m.funcs, fn{typ: 2, body: code(body)})
	}
	return m
}

// compiledIn compiles m once, as Open does, in a runtime of md, and answers
// what makes one call of it under the product's limits.
func compiledIn(t *testing.T, md mode, m mod) func() error {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt := wazero.NewRuntimeWithConfig(ctx, md.config())
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if got := engineOf(rt); got != md.engine {
		t.Fatalf("the runtime runs on %s; want %s", got, md.engine)
	}
	if err := instantiateWASI(ctx, rt); err != nil {
		t.Fatal(err)
	}
	cm, least, err := compile(ctx, rt, rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions(), m.bytes(), shippedCompile(t))
	if err != nil {
		t.Fatal(err)
	}
	return func() error {
		_, err := run(ctx, callContext, rt, cm, least, input{})
		return err
	}
}

func tooDeep(err error) bool {
	return errors.Is(err, port.ErrTrap) && strings.Contains(err.Error(), "stack overflow")
}

// TestACallIsNoDeeperThanCallFrames: in both engines a call deepest frames deep
// answers and one deeper is a stack overflow, called directly or through a
// table; the count is the call's own.
func TestACallIsNoDeeperThanCallFrames(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		t.Run(md.name, func(t *testing.T) {
			t.Parallel()
			for name, at := range map[string]func(int32) mod{
				"direct":          func(d int32) mod { return deepBy(d, nil) },
				"through a table": deepThroughTable,
			} {
				most, over := compiledIn(t, md, at(deepest)), compiledIn(t, md, at(deepest+1))
				if err := most(); err != nil {
					t.Errorf("%s, %d deep = %v; want an answer", name, deepest, err)
				}
				if err := over(); !tooDeep(err) {
					t.Errorf("%s, %d deep = %v; want a stack overflow", name, deepest+1, err)
				}
				if err := most(); err != nil {
					t.Errorf("%s, after the overflow = %v; want the count to start at nought", name, err)
				}
			}

			crash := compiledIn(t, md, deepBy(deepest-1, op(opUnreachable)))
			for range 3 {
				if err := crash(); !errors.Is(err, port.ErrTrap) || tooDeep(err) {
					t.Errorf("a crash deep down = %v; want its own trap", err)
				}
			}

			if err := compiledIn(t, md, everyExit())(); err != nil {
				t.Errorf("many calls one after another = %v; want each taken off as it is left", err)
			}

			most := compiledIn(t, md, deepBy(deepest, nil))
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					for range 10 {
						if err := most(); err != nil {
							t.Errorf("a call beside others = %v; want its own count", err)
							return
						}
					}
				})
			}
			wg.Wait()
		})
	}
}

// widest is a module whose exported rec is depth frames deep, each frame holding
// values values of 64 bits across its call, none a constant. Their sum is
// kept, so the compiler cannot drop them as unused.
func widest(values, depth int) mod {
	var push, add [][]byte
	for i := range values {
		push = append(push, op(opGlobalGet, 0), i32c(int32(i)), op(opI32Add), op(depthI64OfI32))
	}
	for range values - 1 {
		add = append(add, op(depthI64Add))
	}
	return mod{
		types: []fnType{{}},
		funcs: []fn{{typ: 0, body: code(
			code(push...),
			op(opGlobalGet, 0), i32c(1), op(opI32Add), op(opGlobalSet, 0),
			op(opGlobalGet, 0), i32c(int32(depth)), op(depthI32Ne),
			op(opIf, blockEmpty), op(opCall, 0), op(opEnd),
			code(add...), op(depthI32Wrap), op(opGlobalSet, 1),
		)}},
		globals: []int32{0, 0},
		exports: []export{{name: "rec", kind: exportFunc, index: 0}},
	}
}

// TestThePeakOfTheDeepestWidestCall measures what a call allocates to reach
// the deepest frames of the widest function FrameLimit admits, in both engines.
// It measures in a child, so no other test allocates in its window.
func TestThePeakOfTheDeepestWidestCall(t *testing.T) {
	t.Parallel()
	code, out, err := configtest.Rerun(t.Context(), widestPeak)
	if err != nil || code != 0 {
		t.Fatalf("the child that measures the call ended %d, %v:\n%s", code, err, out)
	}
	t.Log(string(out))
}

// widestPeak is the word the peak row's child is given.
const widestPeak = "widest-peak"

func measureWidestPeak(t *testing.T) {
	t.Helper()
	m := widest(FrameLimit-4, deepest)
	frame, err := withinFrameLimit(m.bytes(), FrameLimit)
	if err != nil {
		t.Fatal(err)
	}
	for _, md := range modes() {
		ctx := context.WithoutCancel(t.Context())
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		cm, err := rt.CompileModule(listened(ctx), m.bytes())
		if err != nil {
			t.Fatal(err)
		}
		inst, err := rt.InstantiateModule(ctx, cm, wazero.NewModuleConfig())
		if err != nil {
			t.Fatal(err)
		}
		callCtx, cancel, _ := callContext(ctx)
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err = inst.ExportedFunction("rec").Call(callCtx)
		runtime.ReadMemStats(&after)
		cancel()
		_ = rt.Close(ctx)
		if err != nil {
			t.Errorf("%s: %d frames of %d slots = %.300v; want the deepest reached", md.name, deepest, frame, err)
			continue
		}
		t.Logf("%s: %d frames of %d slots: %d bytes allocated, heap from the system up by %d",
			md.name, deepest, frame, after.TotalAlloc-before.TotalAlloc, after.HeapSys-before.HeapSys)
	}
}

// TestACallWithNoCountIsRefused: a module Open's way compiles runs no function
// under a context that holds no depth, so a way into a module that forgot the
// count fails, rather than running unbounded.
func TestACallWithNoCountIsRefused(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		ctx := context.WithoutCancel(t.Context())
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		cm, err := rt.CompileModule(listened(ctx), widest(1, 1).bytes())
		if err != nil {
			t.Fatal(err)
		}
		inst, err := rt.InstantiateModule(ctx, cm, wazero.NewModuleConfig())
		if err != nil {
			t.Fatal(err)
		}
		_, err = inst.ExportedFunction("rec").Call(ctx)
		if err == nil || !strings.Contains(err.Error(), errUncounted.Error()) {
			t.Errorf("%s: a call with no count = %v; want it refused", md.name, err)
		}
	}
}

// TestAWASICallFromTheDeepestFrameEndsTheSame: the deepest frame a call may
// have still calls WASI, in both engines, and one frame more is refused.
func TestAWASICallFromTheDeepestFrameEndsTheSame(t *testing.T) {
	t.Parallel()
	calling := code(i32c(1), i32c(0), i32c(0), i32c(16), op(opCall, fdWrite), []byte{opDrop})
	for _, md := range modes() {
		if err := compiledIn(t, md, deepBy(callFrames-1, calling))(); err != nil {
			t.Errorf("%s, WASI called %d deep = %v; want an answer", md.name, callFrames-1, err)
		}
		if err := compiledIn(t, md, deepBy(callFrames, calling))(); !tooDeep(err) {
			t.Errorf("%s, WASI called %d deep = %v; want a stack overflow", md.name, callFrames, err)
		}
	}
}

// TestNoCallIsTakenOffTwice: after many calls left every way, a chain too deep
// in the same call is still refused.
func TestNoCallIsTakenOffTwice(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		m := everyExit()
		f := startFn + 1 + uint64(len(m.funcs)-1)
		m = everyExit(i32c(callFrames-1), op(opCall, f))
		m.funcs = append(m.funcs, fn{typ: 1, body: code(
			op(opLocalGet, 0), op(opIf, blockEmpty),
			op(opLocalGet, 0), i32c(1), op(depthI32Sub), op(opCall, f), op(opEnd))})
		if err := compiledIn(t, md, m)(); !tooDeep(err) {
			t.Errorf("%s, a chain %d deep after many calls = %v; want a stack overflow", md.name, callFrames+1, err)
		}
	}
}
