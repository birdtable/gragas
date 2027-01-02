// Package plugin is the one package that imports wazero: the host of
// gragas's plugins. It fills
// port.Plugins: it opens an installed plugin, refusing it before any of its
// code runs, and serves each operation as one call into a fresh instance of
// its WebAssembly module, held to the limits below.
package plugin

import (
	"context"
	"fmt"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// The limits of one call. They are gragas's, and nothing a plugin sends moves them. The request's
// 32 MiB is the codec's, which refuses a request over it before a call starts.
const (
	// TimeLimit is how long one call may run, from the start of its
	// instance to the end of its run, measured by the wall clock; the
	// module's compile at Open is outside it, and has a deadline of its own of
	// the same length. It ends a loop that never does, and
	// is long enough that a busy machine does not end a call that is only
	// slow. It is the product's, and main
	// sets no other: Config.TimeLimit sets one only for a test, in process or
	// by a binary a test's build stamped (gragas-dev preset-plugins
	// -call-limit), which no release build does.
	//
	// A call ended for a depth that may be over the real one is run once more
	// (run): the second run has what the first left of this time, and the
	// compile it may need first has a deadline of its own of this length, so
	// such a call may take this long and once the compile's deadline.
	TimeLimit = 30 * time.Second
	// MemoryLimit is the most linear memory one instance may hold, in bytes.
	MemoryLimit = 256 << 20
	// ResponseLimit is the most bytes a module may write to stdout in one call.
	ResponseLimit = 16 << 20
	// LogLimit is the most bytes of stderr kept of one call; the rest is cut.
	LogLimit = 64 << 10
	// TableLimit is the most entries a module's tables may declare, all of
	// them together, as least size or as most. A table is host memory that
	// MemoryLimit does not hold, 8 bytes an entry, so the limit is held at
	// Open (check C5), and no table grows in a call (RuntimeConfig). The
	// most a shipped plugin declares is 7,941.
	TableLimit = 1 << 14
	// LocalsLimit is the most locals one function of a module may declare,
	// and ModuleLocalsLimit the most all its functions may declare together.
	// Locals are host memory that MemoryLimit does not hold: wazero v1.12.0
	// makes a slice of every function's locals as it compiles
	// (internal/wasm/binary/code.go), and its interpreter keeps about 64 bytes
	// a local, so 2^20 locals in one function of a 171-byte module are 407 MiB
	// allocated at compile, and 100,000 functions of 256 locals, a module of
	// 700 KB, keep 1.8 GiB. Both are held at Open, before the module
	// compiles. The most in a shipped plugin is 17 locals in a function, and
	// 18,801 in all.
	LocalsLimit       = 1 << 10
	ModuleLocalsLimit = 1 << 18
	// FrameLimit is the most slots of the interpreter's value stack one
	// function's frame may take: its parameters, its locals and the most its
	// operands take at once, 8 bytes a slot and a v128 two. wazero v1.12.0
	// keeps every frame of a call on one Go slice it grows by append, and
	// bounds only the frames, at callFrames, so StackLimit is the most a
	// call's value stack can hold, 32 MiB; append's growth holds up to a
	// quarter more, about 40 MiB live at its deepest, and allocates about 6
	// times it on the way, which TestTheValueStackIsHeldToStackLimit holds.
	// It is host memory that MemoryLimit does not hold. Open finds each
	// function's frame by its own pass over the code before the module
	// compiles (height.go): wazero's validator allows 2^27 values a function.
	// The guests it was set from take at most 27 slots in a frame,
	// standin.wasm's (go1.27.4). FrameLimit is the interpreter's measure;
	// SlotSumLimit bounds a frame of native code.
	FrameLimit = 1 << 11
	StackLimit = callFrames * slotSize * FrameLimit
	// BlockLimit is the most blocks a function's code may be nested in at
	// once. wazero's validator and compiler keep a frame for each, and so
	// does Open's pass, so a module of 32 MiB, all blocks, would take
	// hundreds of MiB to read without it. Go nests one block for each place a
	// function resumes; the most in a shipped plugin is 961.
	BlockLimit = 1 << 14
	// BodyLimit is the most bytes one function's body may take. It does not
	// bound a frame of native code: SlotSumLimit does. The longest body in a
	// shipped plugin is 64,455 bytes.
	BodyLimit = 1 << 18
	// SlotSumLimit is the most slots the values of one function's body may
	// take in all. wazero v1.12.0's compiler gives each value kept over a call a
	// slot of its own and reuses none, so a frame of native code grows with this
	// sum, not with the height of the operand stack or the body's length. A
	// value on the stack where a block starts counts again there, since the
	// register allocator holds each for every block. The
	// largest sum in a shipped plugin is 138,013. Under the compiler a
	// recursion of a body of branches at about this limit took about 2 MB a
	// frame, 31 frames and 112 MB allocated a call, and one of calls about
	// 1.6 MB a frame, 63 frames and 190 MB
	// (TestARecursionOfTheWidestBranchingBodyEndsAsAnOverflow and
	// TestARecursionOfTheWidestBodyEndsAsAnOverflow).
	SlotSumLimit = 1 << 18
	// ModuleSlotSumLimit is the most slots the values of all a module's
	// function bodies may take together: compiling takes time with each, and
	// Open's deadline stops a module only between bodies (compileWorkers). It
	// holds a module to 128 bodies at SlotSumLimit. The guests it was set from take
	// at most 12,075,723, 2.8 times within it. At 1<<26 a module of small bodies
	// took over 1.5 GiB to compile.
	ModuleSlotSumLimit = 1 << 25
	// ModuleSquareSumLimit is the most the squares of the bodies' slot sums
	// may come to over a module: several of wazero v1.12.0's compile passes
	// take time with the square of a body, which ModuleSlotSumLimit does not
	// bound. The largest of a shipped plugin is 142,319,139,120.
	ModuleSquareSumLimit = 1 << 39
	// FunctionLimit is the most functions a module may have, imported and
	// defined together. An empty one meets no other cap, and each takes host
	// memory in either engine and a compile of its own under the compiler. The
	// most of the guests it was set from is 4,213.
	FunctionLimit = 1 << 15
	// WalkLimit is the most a function's values may have wazero v1.12.0's
	// compiler walk back over blocks, all together: a value read is sought
	// through the blocks before it, so a body takes time with the values it
	// makes times the blocks and jump targets begun before each, and no pass
	// stops midway through a body. The most in a shipped plugin is
	// 389,725,662, in one function.
	WalkLimit = 1 << 29
	// BulkLimit is the most instructions of one function that fill, copy or
	// lay memory or a table (0xfc 8, 10, 11, 12, 14 and 17). It is part of how a
	// call ends near TimeLimit. The most in one function of a shipped plugin is
	// 103, and the limit leaves about a quarter over that.
	BulkLimit = 128
	// PollLimit is the most entries one poll_oneoff call may list. It bounds
	// the memory the host holds for one call. A guest built by Go lists at
	// most 65,535.
	PollLimit = 1 << 16
	// PartLimit is the most parts one read or write may list (fd_read,
	// fd_pread, fd_write and fd_pwrite). It is part of how a call ends near
	// TimeLimit. A guest built by Go lists one.
	PartLimit = 1 << 10
)

// compileWorkers is how many of wazero's workers compile a module. With more
// than one, each looks at the compile's context before it takes the next
// function, so a deadline stops a module between bodies; with one, wazero
// v1.12.0 never looks, and a compile runs to its end.
const compileWorkers = 2

// callFrames is the most frames wazero v1.12.0's interpreter keeps on its call
// stack (callStackCeiling, internal/engine/interpreter/interpreter.go), and
// slotSize the bytes of one slot of its value stack.
const (
	callFrames = 2000
	slotSize   = 8
)

// pageSize is the size of one page of WebAssembly memory, and wasm32Pages the
// most pages a 32-bit memory can address.
const (
	pageSize    = 64 << 10
	wasm32Pages = 1 << 16
)

// RuntimeConfig is the config of wazero's interpreter, which a host runs on
// unless Compile asked for the compiler, and then where the system refuses the
// compiler the executable memory it maps, as Linux's MemoryDenyWriteExecute
// does. compilerConfig differs from it in the engine alone. No compilation
// cache is set anywhere, so neither engine writes anything to disk.
//
// Its features are WebAssembly 2.0's without reference types, so a module has
// at most one table and no instruction that grows or fills one: wazero v1.12.0
// grows a table without a declared most by appending to a Go slice
// (internal/wasm/table.go), so one table.grow could ask for gigabytes of the
// host's own memory and end the program, not the call. A table then holds
// the entries it declares, which Open holds to TableLimit. Standard Go's and
// TinyGo's guests use none of it.
//
// A call's context ending closes the module. wazero ends a loop of a closed
// module at its head, and stopped, which every module is compiled under, ends a
// recursion at the next function with a listener it enters or leaves, which
// every cycle of calls has, and a call of a WASI
// function at the next one it calls, so code that never yields ends near
// TimeLimit. The page limit is the whole of a 32-bit memory, written out: the
// memory limit is the allocator's (callContext), because wazero refuses a grow
// past its own page limit before it asks the allocator (internal/wasm/memory.go
// in v1.12.0), and a grow refused there looks to the host like any crash. Every
// grow reaches the allocator, which refuses one past MemoryLimit before it
// allocates and records it, so the call ends on memory.
func RuntimeConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfigInterpreter().
		WithCoreFeatures(api.CoreFeaturesV2 &^ api.CoreFeatureReferenceTypes).
		WithMemoryLimitPages(wasm32Pages).
		WithCloseOnContextDone(true)
}

// callContext is a call's context under the product's TimeLimit (within).
func callContext(ctx context.Context) (context.Context, context.CancelFunc, *memory) {
	return within(ctx, TimeLimit)
}

// callsWithin is the limited of a host whose calls may run for limit: the
// product's callContext when limit is zero.
func callsWithin(limit time.Duration) limited {
	if limit == 0 {
		return callContext
	}
	return func(ctx context.Context) (context.Context, context.CancelFunc, *memory) { return within(ctx, limit) }
}

// within is the one place a call's context is made: ctx with limit, and with
// the allocator of one instance's memory, through wazero's
// experimental.WithMemoryAllocator, which a module of the call is instantiated
// under. The allocator answers what it refused, so the call's end is read as
// over memory.
func within(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc, *memory) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	mem := &memory{}
	ctx = experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory { return mem }))
	ctx = context.WithValue(ctx, depthKey{}, new(int))
	ctx = context.WithValue(ctx, pastKey{}, new(bool))
	return ctx, cancel, mem
}

// memory is one instance's linear memory: it grows as the module asks, up to
// MemoryLimit, and records the first size it refused and the most it held. It
// refuses before it allocates, so an instance never holds more than
// MemoryLimit.
type memory struct {
	buf     []byte
	refused int
	peak    int
}

// Reallocate answers the memory grown to n bytes, or nil past MemoryLimit.
func (m *memory) Reallocate(n uint64) []byte {
	if n > MemoryLimit {
		if m.refused == 0 {
			m.refused = MemoryLimit + 1
			if n <= wasm32Pages*pageSize {
				m.refused = int(n)
			}
		}
		return nil
	}
	if n <= uint64(cap(m.buf)) {
		m.buf = m.buf[:n]
		return m.buf
	}
	grown := make([]byte, n, min(max(n, 2*uint64(cap(m.buf))), MemoryLimit))
	copy(grown, m.buf)
	m.buf = grown
	m.peak = max(m.peak, cap(grown))
	return m.buf
}

// Free lets the memory go.
func (m *memory) Free() { m.buf = nil }

// instantiateWASI instantiates WASI preview 1 in rt, listened to by hosted.
func instantiateWASI(ctx context.Context, rt wazero.Runtime) error {
	if _, err := wasi_snapshot_preview1.Instantiate(experimental.WithFunctionListenerFactory(ctx, hosted{}), rt); err != nil {
		return fmt.Errorf("WASI preview 1: %w", err)
	}
	return nil
}
