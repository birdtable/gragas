package plugin

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// manyBodies is a module of enough middling bodies that a compile of it looks
// at its deadline many times.
func manyBodies() []byte {
	body := code(times(100, []byte{opBlock, blockEmpty, opEnd}), times(100, code(op(opLocalGet, 0), op(opDrop))))
	m := oneBody(1, body)
	m.funcs = append(m.funcs, slices.Repeat(m.funcs[len(m.funcs)-1:], 200)...)
	return m.bytes()
}

// compiling is a runtime under the compiler and what compile asks of it.
func underCompiler(t *testing.T) (wazero.Runtime, map[string]api.FunctionDefinition) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt := wazero.NewRuntimeWithConfig(ctx, compilerConfig())
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		t.Fatal(err)
	}
	return rt, rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
}

func overTime(err error) bool {
	var over *plugin.LimitError
	return errors.As(err, &over) && over.What == plugin.LimitTime
}

// TestACompilePastItsDeadlineIsRefusedForTime: with compileWorkers a deadline
// stops a compile between bodies, and the refusal is of its time. One worker of
// wazero's never looks, so the same module under the same deadline compiles to
// its end; the day that changes, this says so.
func TestACompilePastItsDeadlineIsRefusedForTime(t *testing.T) {
	t.Parallel()
	rt, wasi := underCompiler(t)
	wasm := manyBodies()
	if _, _, err := compile(t.Context(), rt, wasi, wasm, time.Nanosecond); !overTime(err) {
		t.Errorf("compile under %d workers = %v; want it over its time", compileWorkers, err)
	}
	within, cancel := context.WithTimeout(t.Context(), time.Nanosecond)
	defer cancel()
	if _, err := rt.CompileModule(experimental.WithCompilationWorkers(within, 1), wasm); err != nil {
		t.Errorf("compile under one worker = %v; want it run to its end", err)
	}
}

// TestACompileItsCallerEndedIsTheCallersError: a context the caller cancelled
// is its own error, never a refusal for time.
func TestACompileItsCallerEndedIsTheCallersError(t *testing.T) {
	t.Parallel()
	rt, wasi := underCompiler(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := compile(ctx, rt, wasi, manyBodies(), TimeLimit)
	if !errors.Is(err, context.Canceled) || overTime(err) {
		t.Errorf("compile under a cancelled context = %v; want %v", err, context.Canceled)
	}
}

// TestACompileWaitsWhileNoTurnIsFree: a compile waits while every turn of the
// host is held, and its deadline starts when its own turn does.
func TestACompileWaitsWhileNoTurnIsFree(t *testing.T) {
	t.Parallel()
	rt, wasi := underCompiler(t)
	const limit, held = 2 * time.Second, 3 * time.Second
	h := &Host{cfg: Config{TimeLimit: limit}, turn: make(chan struct{}, 1)}
	h.turn <- struct{}{}
	done := make(chan error, 1)
	go func() {
		_, _, err := h.inTurn(t.Context(), rt, wasi, wasiMod(1, nil).bytes())
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("a compile ended with %v while another had the turn", err)
	case <-time.After(held):
	}
	<-h.turn
	if err := <-done; err != nil {
		t.Errorf("the compile after %s of waiting = %v; want it compiled", held, err)
	}
}

// TestAModuleRefusedForTimeIsRefusedAtOnceAgain: a host keeps the refusal of a
// module its deadline stopped, and compiles it no second time.
func TestAModuleRefusedForTimeIsRefusedAtOnceAgain(t *testing.T) {
	t.Parallel()
	rt, wasi := underCompiler(t)
	h := &Host{cfg: Config{TimeLimit: time.Nanosecond}, turn: make(chan struct{}, 1)}
	wasm := manyBodies()
	_, _, first := h.inTurn(t.Context(), rt, wasi, wasm)
	if !overTime(first) {
		t.Fatalf("the first compile = %v; want it over its time", first)
	}
	h.cfg.TimeLimit = TimeLimit
	if _, _, again := h.inTurn(t.Context(), rt, wasi, wasm); !errors.Is(again, first) {
		t.Errorf("the second compile = %v; want the first's refusal, kept", again)
	}
}

// TestAFunctionsWalkIsHeldToWalkLimit: each value made after blocks or jumps
// counts one for each begun before it, a read or write of memory two more, and
// one step past the limit is refused.
func TestAFunctionsWalkIsHeldToWalkLimit(t *testing.T) {
	t.Parallel()
	const blocks, more = 100, 10
	empty := times(blocks, []byte{opBlock, blockEmpty, opEnd})
	read := code(op(opLocalGet, 0), op(opDrop))
	jump := code(i32c(0), op(opBrIf, 0))
	load := []byte{0x28, 0x02, 0x00} // i32.load
	walkOf := func(t *testing.T, body ...[]byte) (int64, []byte) {
		t.Helper()
		wasm := oneBody(1, body...).bytes()
		read, err := readModule(wasm, FrameLimit, productBounds())
		if err != nil {
			t.Fatal(err)
		}
		return read.walk, wasm
	}
	jumps := func(reads int) [][]byte {
		return [][]byte{{opBlock, blockEmpty}, times(blocks, jump), op(opEnd), times(reads, read)}
	}
	for _, row := range []struct {
		name      string
		from, to  [][]byte
		wantAdded int64
	}{
		// A read makes one value.
		{"reads", [][]byte{empty}, [][]byte{empty, times(more, read)}, blocks * more},
		// A load makes one value and reads the memory's base and length.
		{"loads", [][]byte{empty, i32c(0), op(opDrop)}, [][]byte{empty, i32c(0), times(more, load), op(opDrop)}, 3 * blocks * more},
		// The block and each of its jumps are begun before the reads.
		{"jumps", jumps(0), jumps(more), (blocks + 1) * more},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			from, _ := walkOf(t, row.from...)
			to, wasm := walkOf(t, row.to...)
			if to-from != row.wantAdded {
				t.Errorf("walk went from %d to %d; want %d more", from, to, row.wantAdded)
			}
			if _, err := readModule(wasm, FrameLimit, bounds{walk: to, slots: ModuleSlotSumLimit}); err != nil {
				t.Errorf("at the limit %d = %v; want it read", to, err)
			}
			_, err := readModule(wasm, FrameLimit, bounds{walk: to - 1, slots: ModuleSlotSumLimit})
			want := "more than the " + strconv.FormatInt(to-1, 10) + " blocks"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("one past the limit = %v; want it refused, %q", err, want)
			}
		})
	}
}

// oneBody is a module whose one large function has locals locals and body as
// its code.
func oneBody(locals int, body ...[]byte) mod {
	return framed(nil, fn{typ: 2, locals: locals, of: i32, body: code(body...)})
}
