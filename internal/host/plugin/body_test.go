package plugin

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/port"
)

// exportGlobal is an export's kind for a global.
const exportGlobal = 3

// long is a module whose exported rec keeps a value across a call again and
// again in one body of about size bytes, then calls itself and never returns,
// and whose exported ok does nothing.
func long(size int) mod {
	var body []byte
	for i := 0; len(body) < size-64; i++ {
		body = append(body, code(op(opGlobalGet, 0), i32c(int32(i)), op(opI32Add), op(opCall, 1), op(opGlobalSet, 1))...)
	}
	return mod{
		types:   []fnType{{}},
		funcs:   []fn{{typ: 0, body: code(op(opGlobalGet, 0), i32c(1), op(opI32Add), op(opGlobalSet, 0), body, op(opCall, 0))}, {typ: 0}, {typ: 0}},
		globals: []int32{0, 0},
		exports: []export{{name: "rec", kind: exportFunc, index: 0}, {name: "ok", kind: exportFunc, index: 2}, {name: "depth", kind: exportGlobal, index: 0}},
	}
}

// TestABodyIsHeldToBodyLimit: a function whose body is past BodyLimit bytes is
// refused, and one within it is admitted.
func TestABodyIsHeldToBodyLimit(t *testing.T) {
	t.Parallel()
	for _, size := range []int{BodyLimit - 64, BodyLimit + 128} {
		_, err := withinFrameLimit(long(size).bytes(), FrameLimit)
		if refused := errors.Is(err, port.ErrModule); refused != (size > BodyLimit) || (!refused && err != nil) {
			t.Errorf("a body of about %d bytes = %v; want refused past %d alone", size, err, BodyLimit)
		}
	}
}

// keeping is a module whose exported rec takes wideResults v128s from a call and
// keeps them over another, rounds times, then calls itself and never returns,
// and whose exported ok does nothing. Each such value gets a slot of 16 bytes
// of rec's native frame, so SlotSumLimit, not BodyLimit, bounds it.
func keeping(rounds int) mod {
	const give, idle, take = 1, 2, 3
	vs := slices.Repeat([]byte{v128}, wideResults)
	round := code(op(opCall, give), op(opCall, idle), op(opCall, take))
	return mod{
		types: []fnType{{}, {results: vs}, {params: vs}},
		funcs: []fn{
			{typ: 0, body: code(op(opGlobalGet, 0), i32c(1), op(opI32Add), op(opGlobalSet, 0), times(rounds, round), op(opCall, 0))},
			{typ: 1, body: times(wideResults, v128c())},
			{typ: 0},
			{typ: 2},
		},
		globals: []int32{0},
		exports: []export{{name: "rec", kind: exportFunc, index: 0}, {name: "ok", kind: exportFunc, index: idle}, {name: "depth", kind: exportGlobal, index: 0}},
	}
}

// wideResults is the v128s a round of keeping keeps, and widestRounds about the
// most rounds SlotSumLimit admits: a round takes their two slots each, and
// three at each of its three calls.
const (
	wideResults  = 64
	widestRounds = (SlotSumLimit - 64) / (2*wideResults + 9)
)

// shifting is keeping's like for jumps: its exported rec has shifted locals of
// v128 and a loop that moves each local's value to its neighbour, leaves a
// branch back to the loop, branches times, then calls itself and never returns.
// Each branch gives every local a new value in the compiler's code.
func shifting(branches int) mod {
	const idle, opLocalSet = 2, 0x21
	move := [][]byte{op(opLocalGet, 0)}
	for i := uint64(1); i < shifted; i++ {
		move = append(move, op(opLocalGet, i), op(opLocalSet, i-1))
	}
	move = append(move, op(opLocalSet, shifted-1))
	back := times(branches, code(i32c(0), []byte{opBrIf, 0}))
	return mod{
		types: []fnType{{}},
		funcs: []fn{
			{locals: shifted, of: v128, body: code(op(opGlobalGet, 0), i32c(1), op(opI32Add), op(opGlobalSet, 0),
				op(opLoop, blockEmpty), code(move...), back, op(opEnd), op(opCall, 0))},
			{typ: 0},
		},
		globals: []int32{0},
		exports: []export{{name: "rec", kind: exportFunc, index: 0}, {name: "ok", kind: exportFunc, index: idle - 1}, {name: "depth", kind: exportGlobal, index: 0}},
	}
}

// shifted is the locals of shifting, and widestBranches about the most branches
// SlotSumLimit admits it: the locals are counted at its start, its loop, its
// moves and both ends, and again at each branch.
const (
	shifted        = 1000
	widestBranches = (SlotSumLimit - 5*2*shifted - 64) / (2*shifted + 9)
)

// TestARecursionOfTheWidestBodyEndsAsAnOverflow: the body with about the widest
// native frame the limits admit,
// recursing, ends as a stack overflow in both engines, the module makes a good
// call after, and what compiling it and the call allocated is logged. It measures in
// a child, so no other test allocates in its window.
func TestARecursionOfTheWidestBodyEndsAsAnOverflow(t *testing.T) {
	t.Parallel()
	code, out, err := configtest.Rerun(t.Context(), widestBody)
	if err != nil || code != 0 {
		t.Fatalf("the child that measures the call ended %d, %v:\n%s", code, err, out)
	}
	t.Log(string(out))
}

// TestARecursionOfTheWidestBranchingBodyEndsAsAnOverflow: as the row above,
// for the body of branches.
func TestARecursionOfTheWidestBranchingBodyEndsAsAnOverflow(t *testing.T) {
	t.Parallel()
	code, out, err := configtest.Rerun(t.Context(), widestBranching)
	if err != nil || code != 0 {
		t.Fatalf("the child that measures the call ended %d, %v:\n%s", code, err, out)
	}
	t.Log(string(out))
}

// widestBody and widestBranching are the words the rows' children are given.
const widestBody, widestBranching = "widest-body", "widest-branches"

func measureWidest(t *testing.T, of func(int) mod, most int) {
	t.Helper()
	wasm := of(most).bytes()
	if _, err := withinFrameLimit(wasm, FrameLimit); err != nil {
		t.Fatal(err)
	}
	if _, err := withinFrameLimit(of(most+most/8).bytes(), FrameLimit); !errors.Is(err, port.ErrModule) {
		t.Fatalf("an eighth more = %v; want refused, or this body is not the widest", err)
	}
	for _, md := range modes() {
		ctx := context.WithoutCancel(t.Context())
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		var start, compiled runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&start)
		cm, err := rt.CompileModule(listened(ctx), wasm)
		runtime.ReadMemStats(&compiled)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: compiling %d bytes of wasm: %d bytes allocated, heap from the system up by %d",
			md.name, len(wasm), compiled.TotalAlloc-start.TotalAlloc, compiled.HeapSys-start.HeapSys)
		inst, err := rt.InstantiateModule(ctx, cm, wazero.NewModuleConfig())
		if err != nil {
			t.Fatal(err)
		}
		// A call gets TimeLimit, and shippedLimit under the race detector.
		callCtx, cancel, _ := within(ctx, shippedCompile(t))
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err = inst.ExportedFunction("rec").Call(callCtx)
		runtime.ReadMemStats(&after)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "stack overflow") {
			t.Errorf("%s: the recursion = %.300v; want a stack overflow", md.name, err)
		}
		deep := inst.ExportedGlobal("depth").Get()
		// The call after gets the same time as the recursion.
		okCtx, cancelOK, _ := within(ctx, shippedCompile(t))
		if _, err := inst.ExportedFunction("ok").Call(okCtx); err != nil {
			t.Errorf("%s: a call after = %.300v; want an answer", md.name, err)
		}
		cancelOK()
		t.Logf("%s: %d bytes of wasm: %d frames entered, %d bytes allocated, heap from the system up by %d",
			md.name, len(wasm), deep, after.TotalAlloc-before.TotalAlloc, after.HeapSys-before.HeapSys)
	}
}
