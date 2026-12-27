package plugin

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/birdtable/gragas/internal/port"
)

// The opcodes the frame rows use beside the assembler's.
const (
	v128        = 0x7b
	opBlock     = 0x02
	opElse      = 0x05
	opSelect    = 0x1b
	opI64Eqz    = 0x50
	opMisc      = 0xfc
	opVec       = 0xfd
	miscFill    = 11
	opV128Const = 0x0c
	opShuffle   = 0x0d
)

// times is n copies of b, one after another.
func times(n int, b []byte) []byte {
	return []byte(strings.Repeat(string(b), n))
}

// v128c is a v128.const of zero.
func v128c() []byte { return append([]byte{opVec, opV128Const}, make([]byte, 16)...) }

// framed is a command that does nothing, beside which the module defines
// these functions, after _start, and declares these types after wasiMod's.
func framed(types []fnType, fns ...fn) mod {
	m := wasiMod(1, nil)
	m.types = append(m.types, types...)
	m.funcs = append(m.funcs, fns...)
	return m
}

// mostFrame is the most slots any function of m takes, as Open's pass finds
// it, failing the row if the pass refuses m or wazero does not compile it.
func mostFrame(t *testing.T, m mod) int {
	t.Helper()
	most, err := withinFrameLimit(m.bytes(), FrameLimit)
	if err != nil {
		t.Fatalf("withinFrameLimit = %v; want the module read", err)
	}
	if err := compiling(t, RuntimeConfig(), m); err != nil {
		t.Fatalf("the row's module = %v; want it compiled, so the row is WebAssembly", err)
	}
	return most
}

// TestAFrameIsItsParamsItsLocalsAndItsHighestStack: the pass finds each
// function's frame as wazero's interpreter lays it out, 8 bytes a slot and a
// v128 two, through the instructions that
// move the stack, and every row's module compiles, so each is WebAssembly
// wazero takes. _start's frame is its 4 locals, so each row is over 4.
func TestAFrameIsItsParamsItsLocalsAndItsHighestStack(t *testing.T) {
	t.Parallel()
	const results6, takesV128 = 3, 4
	types := []fnType{
		results6:  {results: []byte{i32, i32, i32, i32, i32, i32}},
		takesV128: {params: []byte{v128}},
	}[3:]
	shuffle := append([]byte{opVec, opShuffle}, make([]byte, 16)...)
	for _, row := range []struct {
		name string
		fns  []fn
		want int
	}{
		{"operands of one slot", []fn{{typ: 2, body: code(times(10, i32c(0)), times(10, op(opDrop)))}}, 10},
		{"a v128 takes two slots", []fn{{typ: 2, body: code(times(5, v128c()), times(5, op(opDrop)))}}, 10},
		{"locals and operands add", []fn{{typ: 2, locals: 3, body: code(times(4, i32c(0)), times(4, op(opDrop)))}}, 7},
		{"a v128 parameter and its value", []fn{{typ: takesV128, body: code(op(opLocalGet, 0), op(opLocalGet, 0), op(opDrop), op(opDrop))}}, 6},
		{"a call pushes its results", []fn{
			{typ: results6, body: times(6, i32c(0))},
			{typ: 2, body: code(i32c(0), op(opCall, startFn+1), times(7, op(opDrop)))},
		}, 7},
		{"a block's results are what is left at its end", []fn{{typ: 2, body: code(
			op(opBlock, i32), times(7, i32c(0)), times(6, op(opDrop)), op(opEnd),
			times(3, i32c(0)), times(4, op(opDrop)))}}, 7},
		{"the higher arm of an if", []fn{{typ: 2, body: code(
			i32c(0), op(opIf, blockEmpty), times(8, i32c(0)), times(8, op(opDrop)),
			op(opElse), times(3, i32c(0)), times(3, op(opDrop)), op(opEnd))}}, 8},
		{"a branch drops the stack to its block", []fn{{typ: 2, body: code(
			op(opBlock, blockEmpty), times(6, i32c(0)), op(opBr, 0),
			times(3, i32c(0)), times(3, op(opDrop)), op(opEnd))}}, 6},
		{"code after a branch is counted", []fn{{typ: 2, body: code(
			op(opBlock, blockEmpty), op(opBr, 0), times(9, i32c(0)), times(9, op(opDrop)), op(opEnd))}}, 9},
		{"code after unreachable is counted", []fn{{typ: 2, body: code(
			op(opUnreachable), times(9, i32c(0)), times(9, op(opDrop)))}}, 9},
		{"select of v128", []fn{{typ: 2, body: code(v128c(), v128c(), i32c(0), op(opSelect), op(opDrop))}}, 5},
		{"globals", []fn{{typ: 2, body: code(times(6, op(opGlobalGet, 0)), times(6, op(opDrop)))}}, 6},
		{"memory.fill pops three", []fn{{typ: 2, body: code(
			times(3, i32c(0)), times(3, i32c(0)), op(opMisc, miscFill, 0), times(3, op(opDrop)))}}, 6},
		{"a shuffle pops two v128 and pushes one", []fn{{typ: 2, body: code(
			times(3, v128c()), shuffle, op(opDrop), op(opDrop))}}, 6},
		// wazero reads a vector opcode as one byte, so i16x8.abs, 0x80 0x01
		// as the format writes it, is the opcode 0x80 and a nop.
		{"an opcode past 0x7f as wazero reads it", []fn{{typ: 2, body: code(
			times(3, v128c()), []byte{opVec, 0x80, 0x01}, times(3, op(opDrop)))}}, 6},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			m := framed(types, row.fns...)
			m.globals = []int32{0}
			if got := mostFrame(t, m); got != row.want {
				t.Errorf("the most a frame takes = %d slots; want %d", got, row.want)
			}
		})
	}
}

// TestAFramePastTheLimitIsRefusedAtOpen: a module one of whose functions can
// take more than FrameLimit slots of the value stack is refused by check C5 before it
// compiles, the refusal naming the function; one at the limit compiles. Each
// way a frame grows is held: operands, v128s at two slots, locals, and code
// that cannot be reached, which wazero's validator holds values for all the
// same.
func TestAFramePastTheLimitIsRefusedAtOpen(t *testing.T) {
	t.Parallel()
	consts := func(n int) []byte { return code(times(n, i32c(0)), times(n, op(opDrop))) }
	vectors := func(n int) []byte { return code(times(n, v128c()), times(n, op(opDrop))) }
	for _, row := range []struct {
		name string
		f    fn
		over bool
	}{
		{"operands one past the limit", fn{typ: 2, body: consts(FrameLimit + 1)}, true},
		{"planted: operands at the limit", fn{typ: 2, body: consts(FrameLimit)}, false},
		{"v128s one past the limit", fn{typ: 2, body: vectors(FrameLimit/2 + 1)}, true},
		{"planted: v128s at the limit", fn{typ: 2, body: vectors(FrameLimit / 2)}, false},
		{"locals and operands past the limit", fn{typ: 2, locals: 1000, body: consts(FrameLimit - 999)}, true},
		{"planted: locals and operands at the limit", fn{typ: 2, locals: 1000, body: consts(FrameLimit - 1000)}, false},
		{"unreachable code past the limit", fn{typ: 2, body: code(op(opUnreachable), consts(FrameLimit+1))}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			err := compiling(t, RuntimeConfig(), framed(nil, row.f))
			want := fmt.Sprintf("function 1 of its code section can take more than the %d slots", FrameLimit)
			switch {
			case !row.over && err != nil:
				t.Errorf("a frame at the limit = %v; want it compiled", err)
			case row.over && (!errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want)):
				t.Errorf("a frame past the limit = %v; want port.ErrModule naming %q", err, want)
			}
		})
	}
}

// TestTheFrameIsReadBeforeTheModuleCompiles: a module past the frame limit
// that would not compile anyway is refused on its frame, so the pass runs
// before wazero's validator allocates for it. Planted red: the same module
// within the limit is refused as not compiling.
func TestTheFrameIsReadBeforeTheModuleCompiles(t *testing.T) {
	t.Parallel()
	broken := func(n int) mod {
		// i64.eqz of an i32 does not compile, though the pass reads it.
		return framed(nil, fn{typ: 2, body: code(times(n, i32c(0)), op(opI64Eqz), times(n, op(opDrop)))})
	}
	if err := compiling(t, RuntimeConfig(), broken(FrameLimit+1)); !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), "slots") {
		t.Errorf("a module past the frame limit, of a body that does not check = %v; want port.ErrModule on its frame", err)
	}
	if err := compiling(t, RuntimeConfig(), broken(1)); !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), "does not compile") {
		t.Errorf("planted: a module within the frame limit, of a body that does not check = %v; want port.ErrModule, not compiling", err)
	}
}

// TestBlocksPastTheLimitAreRefusedAtOpen: a function whose code is nested in
// more than BlockLimit blocks at once is refused before it compiles, since
// wazero and the pass keep a frame for each block; one at the limit is within it,
// though its walk is past WalkLimit, and one of half as many compiles.
func TestBlocksPastTheLimitAreRefusedAtOpen(t *testing.T) {
	t.Parallel()
	nested := func(n int) mod {
		return framed(nil, fn{typ: 2, body: code(times(n, op(opBlock, blockEmpty)), times(n, op(opEnd)))})
	}
	want := fmt.Sprintf("function 1 of its code section nests more than the %d blocks", BlockLimit)
	if err := compiling(t, RuntimeConfig(), nested(BlockLimit+1)); !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want) {
		t.Errorf("blocks one past the limit = %v; want port.ErrModule naming %q", err, want)
	}
	atLimit := bounds{walk: math.MaxInt64, slots: ModuleSlotSumLimit}
	if _, err := readModule(nested(BlockLimit).bytes(), FrameLimit, atLimit); err != nil {
		t.Errorf("planted: blocks at the limit, whatever their walk = %v; want them read", err)
	}
	if err := compiling(t, RuntimeConfig(), nested(BlockLimit/2)); err != nil {
		t.Errorf("planted: half as many blocks = %v; want them compiled", err)
	}
}

// TestCodeThePassCannotReadIsCodeWazeroRefuses: the pass refuses what it does
// not know, an instruction or a body cut short, and wazero refuses each such
// module too, so the pass never turns away a module wazero would take for an
// instruction it misreads. Planted red: a body the pass reads compiles.
func TestCodeThePassCannotReadIsCodeWazeroRefuses(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		body []byte
	}{
		{"try, of exceptions", code(op(0x06, blockEmpty), op(opEnd))},
		{"return_call, of tail calls", op(0x12, startFn)},
		{"a reserved vector opcode", code(v128c(), []byte{opVec, 0x9a}, op(opDrop))},
		{"an unknown 0xfc opcode", code(i32c(0), op(opMisc, 18), op(opDrop))},
		{"try_table, of exceptions", code(op(0x1f, blockEmpty, 0), op(opEnd))},
		{"a reserved opcode", []byte{0xc5}},
		{"an end too many", code(op(opEnd), op(opEnd))},
		{"a body cut inside a constant", []byte{opI32Const, 0x80}},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			wasm := framed(nil, fn{typ: 2, body: row.body}).bytes()
			if _, err := withinFrameLimit(wasm, FrameLimit); !errors.Is(err, port.ErrModule) {
				t.Errorf("withinFrameLimit = %v; want port.ErrModule", err)
			}
			ctx := context.WithoutCancel(t.Context())
			rt := wazero.NewRuntimeWithConfig(ctx, RuntimeConfig())
			t.Cleanup(func() { _ = rt.Close(ctx) })
			if _, err := rt.CompileModule(ctx, wasm); err == nil {
				t.Errorf("wazero compiled a module the pass refuses")
			}
		})
	}
	if _, err := withinFrameLimit(framed(nil, fn{typ: 2, body: code(i32c(0), op(opDrop))}).bytes(), FrameLimit); err != nil {
		t.Errorf("planted: a body the pass reads = %v; want it read", err)
	}
}

// TestThePassKnowsWazerosVectorOpcodes: the pass knows 236 vector opcodes,
// wazero v1.12.0's, and none of the 20 the format leaves free, so a vector
// instruction is read as wazero reads it or refused as wazero refuses it.
func TestThePassKnowsWazerosVectorOpcodes(t *testing.T) {
	t.Parallel()
	free := []byte{0x9a, 0xa2, 0xa5, 0xa6, 0xaf, 0xb0, 0xb2, 0xb3, 0xb4, 0xbb, 0xc2, 0xc5, 0xc6, 0xcf, 0xd0, 0xd2, 0xd3, 0xd4, 0xe2, 0xee}
	known := 0
	for op := range 256 {
		if vectorKind(byte(op)) != vecNone {
			known++
		}
	}
	if known != 236 {
		t.Errorf("the pass knows %d vector opcodes; want wazero's 236", known)
	}
	for _, op := range free {
		if vectorKind(op) != vecNone {
			t.Errorf("the pass knows the free vector opcode %#x", op)
		}
	}
}

// TestTheGuestsFramesAreWithinTheLimits: frames and blocks of standin.wasm's
// figures compile: at most 27 slots in a frame, and 549 blocks nested at
// once (go1.27.4).
func TestTheGuestsFramesAreWithinTheLimits(t *testing.T) {
	t.Parallel()
	const largest, deepest, locals = 27, 549, 5
	m := framed(nil,
		fn{typ: 1, locals: locals, body: code(times(largest-locals-1, i32c(0)), times(largest-locals-1, op(opDrop)))},
		fn{typ: 2, body: code(times(deepest, op(opBlock, blockEmpty)), times(deepest, op(opEnd)))},
	)
	if got := mostFrame(t, m); got != largest {
		t.Errorf("the frame of standin.wasm's figures = %d slots; want %d", got, largest)
	}
}

// TestABodysSlotsAreHeldToSlotSumLimit: a body whose frame on the value stack
// is within FrameLimit, but whose values take more than SlotSumLimit slots in
// all, is refused: one of calls that each return a thousand v128s, and one of
// loops nested over many locals, and ones of branches, each jump to a loop
// over many locals or out of a block of many results. The pass alone reads a
// refused body; an admitted one is compiled too, so its row is WebAssembly.
func TestABodysSlotsAreHeldToSlotSumLimit(t *testing.T) {
	t.Parallel()
	const idle, results = 2, 1000
	give, take := len(wasiTypes()), len(wasiTypes())+1
	// The module functions follow the imports and its own first one.
	first := uint64(len(wasiImports()) + 1)
	vs := slices.Repeat([]byte{v128}, results)
	calls := func(rounds int) mod {
		return framed([]fnType{{results: vs}, {params: vs}},
			fn{typ: give, body: times(results, v128c())},
			fn{typ: idle},
			fn{typ: take},
			fn{typ: idle, body: times(rounds, code(op(opCall, first), op(opCall, first+1), op(opCall, first+2)))},
		)
	}
	loops := func(deep int) mod {
		return framed(nil, fn{typ: 2, locals: results, body: code(times(deep, op(opLoop, blockEmpty)), times(deep, op(opEnd)))})
	}
	looping := func(parts ...[]byte) mod {
		body := code(op(opLoop, blockEmpty), code(parts...), op(opEnd))
		return framed(nil, fn{typ: 2, locals: results, body: body})
	}
	brIfs := func(n int) mod { return looping(times(n, code(i32c(0), []byte{opBrIf, 0}))) }
	brs := func(n int) mod { return looping(times(n, op(opBr, 0))) }
	table := func(n int) mod {
		labels := binary.AppendUvarint([]byte{opBrTable}, uint64(n))
		return looping(i32c(0), append(labels, make([]byte, n+1)...))
	}
	out := func(n int) mod {
		return framed([]fnType{{results: vs}},
			fn{typ: give, body: code(op(opBlock, uint64(give)), times(results, v128c()), times(n, code(i32c(0), []byte{opBrIf, 0})), op(opEnd))})
	}
	ifs := func(n int, arm []byte) mod {
		body := times(n, code(i32c(0), op(opIf, blockEmpty), arm, op(opEnd)))
		return framed(nil, fn{typ: 2, locals: results, body: body})
	}
	for _, row := range []struct {
		name string
		m    mod
		over bool
	}{
		{"calls of a thousand results", calls(200), true},
		{"planted: fewer such calls", calls(100), false},
		{"loops nested over many locals", loops(200), true},
		{"planted: fewer such loops", loops(100), false},
		{"br_ifs to a loop over many locals", brIfs(300), true},
		{"planted: fewer such br_ifs", brIfs(60), false},
		{"brs to such a loop", brs(300), true},
		{"planted: fewer such brs", brs(60), false},
		{"a br_table of many labels", table(300), true},
		{"planted: a br_table of fewer", table(60), false},
		{"br_ifs out of a block of many results", out(200), true},
		{"planted: fewer of them", out(50), false},
		{"ifs with an else, each a jump more", ifs(100, op(opElse)), true},
		{"planted: as many ifs without", ifs(100, nil), false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			_, err := withinFrameLimit(row.m.bytes(), FrameLimit)
			want := fmt.Sprintf("more than the %d slots its values may take in all", SlotSumLimit)
			switch {
			case !row.over:
				if err != nil {
					t.Errorf("a body within the sum = %v; want it read", err)
				} else if err := compiling(t, RuntimeConfig(), row.m); err != nil {
					t.Errorf("a body within the sum = %v; want it compiled", err)
				}
			case row.over && (!errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want)):
				t.Errorf("a body past the sum = %v; want port.ErrModule naming %q", err, want)
			}
		})
	}
}

// The control instructions the rows of jumps use.
const (
	opBrIf    = 0x0d
	opBrTable = 0x0e
)

// passWithin is the time a row here gives the pass to end.
const passWithin = time.Second

// TestARefusedBrTableEndsAtOnce: a br_table that declares the most labels a
// count holds is refused at the first label the pass refuses, not after the
// rest of its count: one naming no block, and ones past the sum.
func TestARefusedBrTableEndsAtOnce(t *testing.T) {
	t.Parallel()
	table := func(labels ...byte) []byte {
		declared := binary.AppendUvarint([]byte{opBrTable}, math.MaxInt32)
		body := code(op(opLoop, blockEmpty), i32c(0), append(declared, labels...), op(opEnd))
		return framed(nil, fn{typ: 2, locals: 1000, body: body}).bytes()
	}
	for _, row := range []struct {
		name, want string
		wasm       []byte
	}{
		{"a label naming no block", "it branches to a block there is not", table(9)},
		{"labels past the sum", "slots its values may take in all", table(make([]byte, 300)...)},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			refused := make(chan error, 1)
			go func() {
				_, err := withinFrameLimit(row.wasm, FrameLimit)
				refused <- err
			}()
			select {
			case err := <-refused:
				if !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), row.want) {
					t.Errorf("the pass = %v; want port.ErrModule naming %q", err, row.want)
				}
			case <-time.After(passWithin):
				t.Fatalf("the pass had not ended after %s", passWithin)
			}
		})
	}
}

// TestAModulesSlotsAreHeldToModuleSlotSumLimit: functions each within
// SlotSumLimit whose sums together are past ModuleSlotSumLimit are refused,
// and a few fewer of them are read. The pass alone reads them; two of them
// compile, so the rows are WebAssembly.
func TestAModulesSlotsAreHeldToModuleSlotSumLimit(t *testing.T) {
	t.Parallel()
	bodies := manyCalls()
	// Two rounds a body: about 4,000 slots, small enough that the squares stay
	// within ModuleSquareSumLimit. 8,750 bodies pass the limit, and 8,000 do
	// not.
	const rounds = 2
	if err := compiling(t, RuntimeConfig(), bodies(2, rounds)); err != nil {
		t.Fatalf("two of the bodies = %v; want them compiled", err)
	}
	if _, err := withinFrameLimit(bodies(8000, rounds).bytes(), FrameLimit); err != nil {
		t.Errorf("planted: bodies within the module's sum = %v; want them read", err)
	}
	want := fmt.Sprintf("more than the %d slots a module's may in all", ModuleSlotSumLimit)
	if _, err := withinFrameLimit(bodies(8750, rounds).bytes(), FrameLimit); !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want) {
		t.Errorf("bodies past the module's sum = %v; want port.ErrModule naming %q", err, want)
	}
}

// TestAModulesSquaresAreHeldToModuleSquareSumLimit: a few bodies near
// SlotSumLimit, well within ModuleSlotSumLimit together, are refused once the
// squares of their sums pass ModuleSquareSumLimit; fewer of them are read, and
// so are many small bodies with the same slots in all. The pass alone reads
// them.
func TestAModulesSquaresAreHeldToModuleSquareSumLimit(t *testing.T) {
	t.Parallel()
	bodies := manyCalls()
	// A body of 100 rounds takes about 200,000 slots, so 14 pass the limit.
	for _, row := range []struct {
		name      string
		n, rounds int
		over      bool
	}{
		{"a few large bodies", 16, 100, true},
		{"planted: fewer of them", 12, 100, false},
		{"planted: the same slots in small bodies", 1600, 1, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			_, err := withinFrameLimit(bodies(row.n, row.rounds).bytes(), FrameLimit)
			want := fmt.Sprintf("squares of its functions' slots come to more than %d", ModuleSquareSumLimit)
			switch {
			case !row.over && err != nil:
				t.Errorf("bodies within the squares' sum = %v; want them read", err)
			case row.over && (!errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want)):
				t.Errorf("bodies past the squares' sum = %v; want port.ErrModule naming %q", err, want)
			}
		})
	}
}

// manyCalls is a module of n bodies, each of rounds of calls that push and take
// a thousand v128s: two slots a result, about 2,000 slots a round.
func manyCalls() func(n, rounds int) mod {
	const results = 1000
	give, take := len(wasiTypes()), len(wasiTypes())+1
	first := uint64(len(wasiImports()) + 1)
	vs := slices.Repeat([]byte{v128}, results)
	return func(n, rounds int) mod {
		body := times(rounds, code(op(opCall, first), op(opCall, first+1), op(opCall, first+2)))
		m := framed([]fnType{{results: vs}, {params: vs}},
			fn{typ: give, body: times(results, v128c())},
			fn{typ: 2},
			fn{typ: take},
		)
		m.funcs = append(m.funcs, slices.Repeat([]fn{{typ: 2, body: body}}, n)...)
		return m
	}
}

// TestOperandsLiveOverBlocksAreCounted: values that stay on the stack over
// many blocks count at each place that starts one, since wazero's register
// allocator holds every live value for every block. The pass alone reads the
// rows: a body it refuses here is not to be compiled.
func TestOperandsLiveOverBlocksAreCounted(t *testing.T) {
	t.Parallel()
	const values = 2000
	over := func(n int, unit ...byte) []byte {
		var body []byte
		for range values {
			body = append(body, 0x41, 0x00, 0x28, 0x02, 0x00) // i32.const 0, i32.load
		}
		body = append(body, bytes.Repeat(unit, n)...)
		body = append(body, bytes.Repeat([]byte{0x6a}, values-1)...) // i32.add
		return framed(nil, fn{typ: 2, body: code(append(body, 0x1a))}).bytes()
	}
	var (
		blocks = []byte{opBlock, blockEmpty, opEnd}
		brIfs  = []byte{opBlock, blockEmpty, 0x41, 0x00, opBrIf, 0x00, 0x41, 0x00, opBrIf, 0x00, opEnd}
		loops  = []byte{opLoop, blockEmpty, opEnd}
		ifs    = []byte{0x41, 0x00, 0x04, blockEmpty, opEnd}
		elses  = []byte{0x41, 0x00, 0x04, blockEmpty, opElse, opEnd}
		fills  = []byte{0x41, 0x00, 0x41, 0x00, 0x41, 0x00, 0xfc, 0x0b, 0x00}
		tables = []byte{0x41, 0x00, 0x41, 0x00, 0x41, 0x00, 0xfc, 0x11, 0x00}
	)
	// Each count over is past SlotSumLimit only while every place of its unit
	// is counted.
	for _, row := range []struct {
		name string
		unit []byte
		n    int
		over bool
	}{
		{"blocks", blocks, 200, true},
		{"br_ifs", brIfs, 50, true},
		{"loops", loops, 80, true},
		{"ifs", ifs, 80, true},
		{"ifs with an else", elses, 50, true},
		{"memory.fills", fills, 150, true},
		{"table.fills", tables, 150, true},
		{"planted: a few blocks", blocks, 40, false},
		{"planted: a few br_ifs", brIfs, 15, false},
		{"planted: a few memory.fills", fills, 40, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			_, err := withinFrameLimit(over(row.n, row.unit...), FrameLimit)
			want := fmt.Sprintf("more than the %d slots its values may take in all", SlotSumLimit)
			switch {
			case !row.over:
				if err != nil {
					t.Errorf("values live over a few = %v; want the body read", err)
				}
			case !errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want):
				t.Errorf("values live over many = %v; want port.ErrModule naming %q", err, want)
			}
		})
	}
}

// TestAModulesFunctionsAreHeldToFunctionLimit: a module of one function more
// than FunctionLimit, imported and defined together, is refused at open, and
// one of FunctionLimit is read. Empty functions meet no other cap.
func TestAModulesFunctionsAreHeldToFunctionLimit(t *testing.T) {
	t.Parallel()
	empty := framed(nil)
	rest := FunctionLimit - len(empty.imports) - len(empty.funcs)
	for _, row := range []struct {
		name string
		n    int
		over bool
	}{
		{"one past the limit", rest + 1, true},
		{"planted: at the limit", rest, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			m := framed(nil, slices.Repeat([]fn{{typ: 2}}, row.n)...)
			_, err := withinFrameLimit(m.bytes(), FrameLimit)
			want := fmt.Sprintf("more than the %d functions", FunctionLimit)
			switch {
			case !row.over && err != nil:
				t.Errorf("a module of FunctionLimit functions = %v; want it read", err)
			case row.over && (!errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), want)):
				t.Errorf("a module of one function more = %v; want port.ErrModule naming %q", err, want)
			}
		})
	}
}
