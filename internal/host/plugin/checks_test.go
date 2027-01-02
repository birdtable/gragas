package plugin

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// Opcodes only these rows use.
const (
	checksNop          = 0x01
	checksElse         = 0x05
	checksRefFunc      = 0xd2
	checksMemoryFill   = 0x0b
	checksMiscellanies = 0xfc
)

// commandOf is a command that runs start as _start and has after it one
// function of type () -> () for each body, the first at startFn+1.
func commandOf(start []byte, bodies ...[]byte) mod {
	m := wasiMod(1, start)
	for _, body := range bodies {
		m.funcs = append(m.funcs, fn{typ: 2, body: body})
	}
	return m
}

// calls is a call of each function of at, each by its place after _start.
func calls(at ...uint64) []byte {
	var out [][]byte
	for _, i := range at {
		out = append(out, op(opCall, startFn+i))
	}
	return code(out...)
}

// nops is n instructions that do nothing, a byte each.
func nops(n int) []byte { return slices.Repeat([]byte{checksNop}, n) }

// over is piece n times over.
func over(n int, piece []byte) []byte { return slices.Repeat(piece, n) }

// throughTable is one call, through table 0, of entry 0.
func throughTable() []byte { return code(i32c(0), op(opCallIndirect, 2, 0)) }

// tableOf is m with one table of one entry, which segment fills.
func tableOf(m mod, segment []byte) mod {
	m.tables = []limits{{least: 1, most: 1}}
	m.elements = [][]byte{segment}
	return m
}

// activeSegment is an element segment that puts function startFn+i in table 0.
func activeSegment(i uint64) []byte {
	return code([]byte{0x00}, i32c(0), []byte{opEnd, 0x01, byte(startFn + i)})
}

// weightsOf is the choice of listeners of wasm, as compile makes it.
func weightsOf(t *testing.T, wasm []byte) (reading, []int) {
	t.Helper()
	read, err := readModule(wasm, FrameLimit, productBounds())
	if err != nil {
		t.Fatal(err)
	}
	return read, picksOf(wasm, read).weights
}

// TestEachRuleGivesAFunctionItsListener: each rule alone gives its function a
// listener, and the weight is 1 and the most frames of functions with none
// above it. A function no rule names has none.
func TestEachRuleGivesAFunctionItsListener(t *testing.T) {
	t.Parallel()
	started := startFn + 2
	fill := code(i32c(0), i32c(0), i32c(0), []byte{checksMiscellanies, checksMemoryFill, 0x00})
	outside := commandOf(nil, nil, nil, nil)
	outside.exports = append(outside.exports, export{name: "other", kind: exportFunc, index: startFn + 1})
	outside.start = &started
	segment := func(s []byte) mod {
		return tableOf(commandOf(calls(1), throughTable(), calls(3), nil), s)
	}
	rows := []struct {
		name string
		m    mod
		want []int
	}{
		{"exported or started", outside, []int{1, 1, 1, 0}},
		{"a call through a table", tableOf(commandOf(calls(1), throughTable(), nil), activeSegment(2)), []int{1, 2, 0}},
		{"a cycle of calls", commandOf(calls(1), calls(2), calls(1)), []int{1, 2, 0}},
		{"a fill of memory", commandOf(calls(1, 2), fill, nil), []int{2, 1, 0}},
		{"five frames", commandOf(calls(1), calls(2), calls(3), calls(4), calls(5), calls(6), nil), []int{2, 0, 5, 0, 0, 0, 0}},
		{"its own code past the bound", commandOf(calls(1, 2), nops(unlistenedBytes-1), nops(unlistenedBytes-2)), []int{2, 1, 0}},
		{"code counted at each call site", commandOf(calls(1), calls(2, 2), nops(2100)), []int{1, 2, 0}},
		{"a stretch past BodyLimit", commandOf(code(over(66, calls(1)), calls(2)), nops(4000), nil), []int{2, 1, 0}},
		{"a stretch within BodyLimit", commandOf(code(over(65, calls(1)), calls(2)), nops(4000), nil), []int{2, 0, 0}},
		{"a stretch through a table", tableOf(commandOf(calls(1), over(66, throughTable()), nops(4000), nil), activeSegment(2)), []int{1, 1, 1, 0}},
		{"a stretch through a table within BodyLimit", tableOf(commandOf(calls(1), over(65, throughTable()), nops(4000), nil), activeSegment(2)), []int{1, 2, 0, 0}},
		{"nothing to leave out", commandOf(nil), nil},
		{"an active segment of a named table", segment(code([]byte{0x02, 0x00}, i32c(0), []byte{opEnd, 0x00, 0x01, startFn + 2})), []int{1, 3, 0, 0}},
		{"a passive segment", segment([]byte{0x01, 0x00, 0x01, startFn + 2}), []int{1, 3, 0, 0}},
		{"a declared segment", segment([]byte{0x03, 0x00, 0x01, startFn + 2}), []int{1, 3, 0, 0}},
		{"a segment of expressions", segment(code([]byte{0x04}, i32c(0), []byte{opEnd, 0x01, checksRefFunc, startFn + 2, opEnd})), []int{1, 3, 0, 0}},
		{"a passive segment of expressions", segment([]byte{0x05, funcref, 0x01, checksRefFunc, startFn + 2, opEnd}), []int{1, 3, 0, 0}},
		{"a segment of no form read", segment([]byte{0x09}), nil},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			if _, got := weightsOf(t, row.m.bytes()); !slices.Equal(got, row.want) {
				t.Errorf("weights = %v; want %v", got, row.want)
			}
		})
	}
}

// madeModule is a command whose functions call each other, directly and
// through a table, cycles among them, each call a level less of n levels, and
// are of many lengths.
func madeModule(r *configtest.Draw) mod {
	const levels = 7
	count := 3 + r.IntN(12)
	m := wasiMod(1, code(i32c(levels), op(opCall, startFn+1)))
	segment := code([]byte{0x00}, i32c(0), []byte{opEnd, byte(count)})
	for i := range count {
		less := code(op(opLocalGet, 0), i32c(1), op(opI32Sub))
		var body []byte
		for range 1 + r.IntN(2) {
			// Mostly forward, so chains of functions with no listener are long.
			to := uint64(min(i+1, count-1))
			if r.IntN(3) == 0 {
				to = uint64(r.IntN(count))
			}
			if r.IntN(5) == 0 {
				body = code(body, less, i32c(int32(to)), op(opCallIndirect, 1, 0))
			} else {
				body = code(body, less, op(opCall, startFn+1+to))
			}
		}
		size := []int{0, 300, 1500}[r.IntN(3)]
		m.funcs = append(m.funcs, fn{typ: 1, body: code(op(opLocalGet, 0), op(opIf, blockEmpty), body, op(opEnd), nops(size))})
		segment = append(segment, byte(startFn+1+i))
	}
	m.tables = []limits{{least: count, most: count}}
	m.elements = [][]byte{segment}
	return m
}

// reaches is the bytes of code and the frames that a function with no listener
// can run and stack before the next check, by the defined function's place.
func reaches(t *testing.T, read reading, weights []int, u int, seen map[int][2]int) (size, frames int) {
	t.Helper()
	if got, ok := seen[u]; ok {
		if got[1] == 0 {
			t.Fatalf("function %d is in a cycle with no listener", u)
		}
		return got[0], got[1]
	}
	seen[u] = [2]int{}
	f := read.defined[u]
	if f.indirect > 0 || f.bulk {
		t.Fatalf("function %d, with no listener, calls through a table or fills", u)
	}
	size, frames = f.size, 1
	for _, i := range f.direct {
		if v := i - read.imported; v >= 0 && weights[v] == 0 {
			s, n := reaches(t, read, weights, v, seen)
			size, frames = size+s, max(frames, n+1)
		}
	}
	seen[u] = [2]int{size, frames}
	return size, frames
}

// withinItsStretches fails t where the listeners of wasm leave past the bounds
// a function with none, or the calls of one with a listener. held is every
// function a table of the module can hold, or more.
func withinItsStretches(t *testing.T, wasm []byte) {
	t.Helper()
	read, weights := weightsOf(t, wasm)
	if weights == nil {
		return
	}
	_, held, ok := reachable(wasm, len(read.defined)+read.imported)
	if !ok {
		t.Fatal("its sections cannot be read")
	}
	seen := map[int][2]int{}
	through := 0
	for _, i := range held {
		if v := i - read.imported; v >= 0 && weights[v] == 0 {
			size, _ := reaches(t, read, weights, v, seen)
			through = max(through, size)
		}
	}
	for u, f := range read.defined {
		if weights[u] == 0 {
			size, frames := reaches(t, read, weights, u, seen)
			if size > unlistenedBytes || frames > unlistenedFrames {
				t.Errorf("function %d with no listener reaches %d bytes and %d frames", u, size, frames)
			}
			continue
		}
		stretch := f.indirect * through
		for _, i := range f.direct {
			if v := i - read.imported; v >= 0 && weights[v] == 0 {
				size, _ := reaches(t, read, weights, v, seen)
				stretch += size
			}
		}
		if stretch > BodyLimit {
			t.Errorf("function %d calls %d bytes of code with no listener, past %d", u, stretch, BodyLimit)
		}
	}
}

// counting is a listener of every function that keeps the frames a call is in
// and the most it was in, and says where the count the host keeps is under
// them.
type counting struct {
	now, most, under int
}

func (c *counting) NewFunctionListener(api.FunctionDefinition) experimental.FunctionListener {
	return c
}

func (c *counting) Before(ctx context.Context, _ api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	c.now++
	c.most = max(c.most, c.now)
	if depth, ok := ctx.Value(depthKey{}).(*int); ok && *depth < c.now {
		c.under++
	}
}

func (c *counting) After(context.Context, api.Module, api.FunctionDefinition, []uint64) { c.now-- }

func (c *counting) Abort(context.Context, api.Module, api.FunctionDefinition, error) { c.now-- }

// countedCall is one call of m in a runtime of md with c beside the host's
// listeners.
func countedCall(t *testing.T, md mode, m mod, c *counting) error {
	t.Helper()
	ctx := context.WithValue(context.WithoutCancel(t.Context()), alsoListened{}, experimental.FunctionListenerFactory(c))
	return compiledUnderMode(ctx, t, md, m)()
}

// compiledUnderMode is compiledIn with m compiled under ctx.
func compiledUnderMode(ctx context.Context, t *testing.T, md mode, m mod) func() error {
	t.Helper()
	rt := wazero.NewRuntimeWithConfig(ctx, md.config())
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if err := instantiateWASI(ctx, rt); err != nil {
		t.Fatal(err)
	}
	cm, err := compileWithin(context.WithValue(ctx, picksKey{}, picksFor(t, m.bytes())), rt, m.bytes(), shippedCompile(t))
	if err != nil {
		t.Fatal(err)
	}
	return func() error {
		_, err := run(ctx, callContext, rt, cm, pageSize, input{})
		return err
	}
}

func picksFor(t *testing.T, wasm []byte) stopped {
	t.Helper()
	read, err := readModule(wasm, FrameLimit, productBounds())
	if err != nil {
		t.Fatal(err)
	}
	return picksOf(wasm, read)
}

// TestTheCountIsNeverUnderTheRealDepth: over made modules, at every function
// entered the depth the host counts is at least the frames the call is in, and
// no stretch of code between two checks is past its bound.
func TestTheCountIsNeverUnderTheRealDepth(t *testing.T) {
	t.Parallel()
	partial := 0
	for seed := range uint64(150) {
		m := madeModule(configtest.NewDraw(seed))
		withinItsStretches(t, m.bytes())
		if picksFor(t, m.bytes()).weights != nil {
			partial++
		}
		for _, md := range modes() {
			c := &counting{}
			if err := countedCall(t, md, m, c); err != nil {
				t.Fatalf("seed %d, %s: %v", seed, md.name, err)
			}
			if c.under > 0 {
				t.Errorf("seed %d, %s: the count was under the real depth at %d entries", seed, md.name, c.under)
			}
		}
	}
	if partial < 20 {
		t.Errorf("%d of the made modules leave a function with no listener; want more, or the row shows nothing", partial)
	}
}

// returningThroughSeven is a command in which f calls g through a table and g
// comes back to f through seven functions, for ever.
func returningThroughSeven() mod {
	const f, g = 1, 2
	bodies := [][]byte{throughTable()}
	for i := range uint64(7) {
		bodies = append(bodies, calls(g+i+1))
	}
	bodies = append(bodies, calls(f))
	return tableOf(commandOf(calls(f), bodies...), activeSegment(g))
}

// TestARecursionThroughATableEndsWithinTheFrames: a recursion that goes
// through a table and back through functions with no listener ends as a stack
// overflow at no more than deepest real frames, in both engines.
func TestARecursionThroughATableEndsWithinTheFrames(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		t.Run(md.name, func(t *testing.T) {
			t.Parallel()
			c := &counting{}
			if err := countedCall(t, md, returningThroughSeven(), c); !tooDeep(err) {
				t.Errorf("the recursion = %v; want a stack overflow", err)
			}
			if c.most > deepest || c.under > 0 {
				t.Errorf("%d real frames, the count under them %d times; want at most %d and none", c.most, c.under, deepest)
			}
		})
	}
}

// countedOver is a command that writes "a" to stdout and to its log, then
// recurses levels deep in one function that can call a chain of three with no
// listener, which it never does: counted four frames a level where it is one.
// It runs then at the end.
func countedOver(levels int32, then []byte) mod {
	const f = startFn + 1
	m := wasiMod(1, code(
		i32c(100), i32c('a'), memArg(opI32Store8, 0, 0),
		write(1, 100, 1, 0), write(2, 100, 1, 0),
		i32c(levels), op(opCall, f), then))
	m.funcs = append(m.funcs,
		fn{typ: 1, body: code(op(opLocalGet, 0), op(opIf, blockEmpty),
			op(opLocalGet, 0), i32c(1), op(opI32Sub), op(opCall, f),
			op(checksElse), i32c(0), op(opIf, blockEmpty), op(opCall, f+1), op(opEnd), op(opEnd))},
		fn{typ: 2, body: op(opCall, f+2)},
		fn{typ: 2, body: op(opCall, f+3)},
		fn{typ: 2})
	return m
}

// twoRuns is a call of m, its listeners picked, and what runs it again; asked
// counts how often the second copy was asked for, and logged holds the last
// log a crash would show.
type twoRuns struct {
	rt       wazero.Runtime
	cm       wazero.CompiledModule
	least    int
	asked    int
	all      wazero.CompiledModule
	noSecond error
}

func newTwoRuns(t *testing.T, m mod) *twoRuns {
	t.Helper()
	rt, cm, least := compiled(t, m)
	all, err := compileWithin(context.WithoutCancel(t.Context()), rt, m.bytes(), TimeLimit)
	if err != nil {
		t.Fatal(err)
	}
	return &twoRuns{rt: rt, cm: cm, least: least, all: all}
}

// newTwoRunsIn is newTwoRuns in a runtime of md.
func newTwoRunsIn(t *testing.T, md mode, m mod) *twoRuns {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt := wazero.NewRuntimeWithConfig(ctx, md.config())
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if err := instantiateWASI(ctx, rt); err != nil {
		t.Fatal(err)
	}
	cm, err := compileWithin(context.WithValue(ctx, picksKey{}, picksFor(t, m.bytes())), rt, m.bytes(), shippedCompile(t))
	if err != nil {
		t.Fatal(err)
	}
	all, err := compileWithin(ctx, rt, m.bytes(), shippedCompile(t))
	if err != nil {
		t.Fatal(err)
	}
	return &twoRuns{rt: rt, cm: cm, least: pageSize, all: all}
}

func (r *twoRuns) call(ctx context.Context, limit limited) ([]byte, error) {
	return run(ctx, limit, r.rt, r.cm, r.least, input{every: func(context.Context) (wazero.CompiledModule, error) {
		r.asked++
		return r.all, r.noSecond
	}})
}

// TestACallCountedTooDeepIsRunAgain: a call that the count ends and that is in
// truth within the frames answers, by one second run, and nothing of the
// first; one that is too deep in truth ends as a stack overflow, with no third
// run; and a second copy that cannot be made ends the call with its error.
func TestACallCountedTooDeepIsRunAgain(t *testing.T) {
	t.Parallel()
	within := newTwoRuns(t, countedOver(600, nil))
	if out, err := within.call(t.Context(), callContext); err != nil || string(out) != "a" || within.asked != 1 {
		t.Errorf("600 levels, counted over = %q, %v after %d second copies; want \"a\", nil, 1", out, err, within.asked)
	}
	for _, md := range modes() {
		in := newTwoRunsIn(t, md, countedOver(600, nil))
		if out, err := in.call(t.Context(), callContext); err != nil || string(out) != "a" || in.asked != 1 {
			t.Errorf("%s, 600 levels = %q, %v after %d second copies; want \"a\", nil, 1", md.name, out, err, in.asked)
		}
	}
	crashed := newTwoRuns(t, countedOver(600, op(opUnreachable)))
	_, err := crashed.call(t.Context(), callContext)
	if c, ok := errors.AsType[*crash](err); !ok || c.log != "a" || !strings.Contains(c.why, "unreachable") || crashed.asked != 1 {
		t.Errorf("a crash in the second run = %v after %d second copies; want its own and the log of it alone", err, crashed.asked)
	}
	over := newTwoRuns(t, countedOver(deepest, nil))
	if _, err := over.call(t.Context(), callContext); !tooDeep(err) || over.asked != 1 {
		t.Errorf("%d levels = %v after %d second copies; want a stack overflow after 1", deepest, err, over.asked)
	}
	none := newTwoRuns(t, countedOver(600, nil))
	none.noSecond = errors.New("no second copy")
	if _, err := none.call(t.Context(), callContext); !errors.Is(err, none.noSecond) {
		t.Errorf("with no second copy = %v; want its error", err)
	}
}

// TestAFirstRunThatEndsInItsStartSectionLetsItsMemoryGo: wazero answers no
// module where the start section fails, so nothing closes the instance, and
// its memory is freed before the second run starts.
func TestAFirstRunThatEndsInItsStartSectionLetsItsMemoryGo(t *testing.T) {
	t.Parallel()
	m := countedOver(600, nil)
	at := startFn
	m.start = &at
	r := newTwoRuns(t, m)
	var mems []*memory
	keeping := func(ctx context.Context) (context.Context, context.CancelFunc, *memory) {
		next, cancel, mem := callContext(ctx)
		mems = append(mems, mem)
		return next, cancel, mem
	}
	held := -1
	_, err := run(t.Context(), keeping, r.rt, r.cm, r.least, input{every: func(context.Context) (wazero.CompiledModule, error) {
		held = len(mems[0].buf)
		return r.all, nil
	}})
	if err != nil || held != 0 {
		t.Errorf("= %v, with %d bytes of the first run held at the second; want nil and none", err, held)
	}
}

// TestNoOtherEndIsRunAgain: a crash, an exit, a time limit, a memory limit, a
// caller's end and a recursion every function of which has a listener each end
// the call as they are, with no second run.
func TestNoOtherEndIsRunAgain(t *testing.T) {
	t.Parallel()
	brief := callsWithin(100 * time.Millisecond)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for _, row := range []struct {
		name  string
		m     mod
		ctx   context.Context
		limit limited
	}{
		{"a trap", countedOver(5, op(opUnreachable)), t.Context(), callContext},
		{"an exit", countedOver(5, exit(1)), t.Context(), callContext},
		{"a time limit", countedOver(5, code(op(opLoop, blockEmpty), op(opBr, 0), op(opEnd))), t.Context(), brief},
		{"a response limit", countedOver(5, code(op(opLoop, blockEmpty), write(1, 0, pageSize, 0), op(opBr, 0), op(opEnd))), t.Context(), callContext},
		{"a memory limit", countedOver(5, code(i32c(wasm32Pages-1), op(opMemoryGrow, 0), op(opDrop))), t.Context(), callContext},
		{"a caller's end", countedOver(600, nil), ended, callContext},
		{"every function listened to", deepBy(deepest+1, nil), t.Context(), callContext},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			r := newTwoRuns(t, row.m)
			_, err := r.call(row.ctx, row.limit)
			if err == nil || r.asked != 0 {
				t.Errorf("= %v after %d second copies; want an error and none", err, r.asked)
			}
		})
	}
}

// TestBothRunsShareOneTimeLimit: the second run's deadline is the first's, by
// as much as what runs between them, and not a limit of its own.
func TestBothRunsShareOneTimeLimit(t *testing.T) {
	t.Parallel()
	const first, later = time.Hour, 3 * time.Hour
	var ends []time.Time
	seen := &deadlines{}
	m := countedOver(600, nil)
	ctx := context.WithValue(context.WithoutCancel(t.Context()), alsoListened{}, experimental.FunctionListenerFactory(seen))
	rt, cm, least := compiledUnder(t, ctx, m)
	limit := func(ctx context.Context) (context.Context, context.CancelFunc, *memory) {
		d := first
		if len(ends) > 0 {
			d = later
		}
		ctx, cancel, mem := within(ctx, d)
		end, _ := ctx.Deadline()
		ends = append(ends, end)
		return ctx, cancel, mem
	}
	// The second run is the same copy: only its deadline is asked of it, and it
	// ends as the first did.
	_, err := run(t.Context(), limit, rt, cm, least, input{every: func(context.Context) (wazero.CompiledModule, error) { return cm, nil }})
	if !tooDeep(err) || len(ends) != 2 || len(seen.at) != 2 {
		t.Fatalf("= %v with %d limits and %d starts; want two runs", err, len(ends), len(seen.at))
	}
	if gap := seen.at[1].Sub(seen.at[0]); gap > time.Minute {
		t.Errorf("the second run ends %v after the first; want the first's deadline", gap)
	}
}

// deadlines keeps the deadline each run's _start is under.
type deadlines struct{ at []time.Time }

func (d *deadlines) NewFunctionListener(def api.FunctionDefinition) experimental.FunctionListener {
	if def.Index() != startFn {
		return nil
	}
	return d
}

func (d *deadlines) Before(ctx context.Context, _ api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	end, _ := ctx.Deadline()
	d.at = append(d.at, end)
}

func (d *deadlines) After(context.Context, api.Module, api.FunctionDefinition, []uint64) {}

func (d *deadlines) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// TestTheSecondCopyIsMadeOnceAndToldOnce: two calls side by side that both
// need the copy with every listener make it once, each is told to CallDone
// once, and a call that waits for the turn to compile it ends with its own
// ctx.
func TestTheSecondCopyIsMadeOnceAndToldOnce(t *testing.T) {
	t.Parallel()
	m := countedOver(600, nil).bytes()
	r := newRig(t, manifestOf(t, m), m)
	var mu sync.Mutex
	told := 0
	r.host.cfg.Clock = stoppedClock{}
	r.host.cfg.CallDone = func(Call) {
		mu.Lock()
		defer mu.Unlock()
		told++
	}
	p, err := r.open(t)
	if err != nil {
		t.Fatal(err)
	}
	o := p.(*opened)
	if err := o.ready(t.Context()); err != nil {
		t.Fatal(err)
	}

	done, err := r.host.takeTurn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	waiting, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := o.everyFrame(waiting); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a call that waits past its end = %v; want its ctx's error", err)
	}
	done()

	before := r.host.compiles
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			out, err := o.call(t.Context(), nil, func() Call { return Call{} })
			if err != nil || string(out) != "a" {
				t.Errorf("a call = %q, %v; want \"a\"", out, err)
			}
		})
	}
	wg.Wait()
	if n := r.host.compiles - before; n != 1 || told != 2 {
		t.Errorf("%d compiles and %d calls told; want 1 and 2", n, told)
	}
}

// longStretches is a command whose function with a listener runs its own body
// and calls code with none, each just under BodyLimit, and calls itself twice,
// that many levels: work that no check ends but the ones at its function.
func longStretches(levels int32) mod {
	const f, leaf = startFn + 1, startFn + 2
	set := code(i32c(1), op(opGlobalSet, 0))
	own := over((BodyLimit-1024)/len(set), set)
	m := wasiMod(1, code(i32c(levels), op(opCall, f)))
	m.globals = []int32{0}
	again := code(op(opLocalGet, 0), i32c(1), op(opI32Sub), op(opCall, f))
	m.funcs = append(m.funcs,
		fn{typ: 1, body: code(op(opLocalGet, 0), op(opIf, blockEmpty), own, over(65, op(opCall, leaf)), again, again, op(opEnd))},
		fn{typ: 2, body: over(4000/len(set), set)})
	return m
}

// TestAStretchAtTheBoundEndsNearTheTimeLimit: with its own body and the code
// it calls each just under BodyLimit, a recursion ends over its time, in both
// engines, and near the limit. One level is one such stretch, whose time is
// logged.
func TestAStretchAtTheBoundEndsNearTheTimeLimit(t *testing.T) {
	t.Parallel()
	m := longStretches(40)
	if _, w := weightsOf(t, m.bytes()); len(w) != 3 || w[2] != 0 {
		t.Fatalf("weights = %v; want the called function with no listener, or the row shows nothing", w)
	}
	for _, md := range modes() {
		t.Run(md.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.WithoutCancel(t.Context())
			rt := wazero.NewRuntimeWithConfig(ctx, md.config())
			t.Cleanup(func() { _ = rt.Close(ctx) })
			if err := instantiateWASI(ctx, rt); err != nil {
				t.Fatal(err)
			}
			cm, err := compileWithin(context.WithValue(ctx, picksKey{}, picksFor(t, m.bytes())), rt, m.bytes(), shippedCompile(t))
			if err != nil {
				t.Fatal(err)
			}
			once := compiledUnderMode(context.WithoutCancel(t.Context()), t, md, longStretches(1))
			timer, stop := context.WithTimeout(t.Context(), time.Hour)
			defer stop()
			if err := once(); err != nil {
				t.Fatal(err)
			}
			end, _ := timer.Deadline()
			t.Logf("one stretch at the bound: %v", time.Hour-time.Until(end))
			ran := make(chan error, 1)
			go func() {
				_, err := run(ctx, callsWithin(short), rt, cm, pageSize, input{})
				ran <- err
			}()
			select {
			case err := <-ran:
				if limitOf(err) != plugin.LimitTime {
					t.Errorf("= %v; want over the time limit", err)
				}
			case <-time.After(hard):
				t.Fatalf("no end within %v of a limit of %v", hard, short)
			}
		})
	}
}

// TestACallWithoutACountIsStillRefused: a function with a listener, under a
// context with no depth, runs nothing, as every function did.
func TestACallWithoutACountIsStillRefused(t *testing.T) {
	t.Parallel()
	rt, cm, least := compiled(t, countedOver(1, nil))
	bare := func(ctx context.Context) (context.Context, context.CancelFunc, *memory) {
		ctx, cancel := context.WithTimeout(ctx, growTime)
		return ctx, cancel, &memory{}
	}
	if _, err := run(t.Context(), bare, rt, cm, least, input{}); !errors.Is(err, port.ErrTrap) || !strings.Contains(err.Error(), errUncounted.Error()) {
		t.Errorf("= %v; want %v", err, errUncounted)
	}
}

// TestNoShippedPluginHasAStretchPastItsBound: in every module of gragas's own
// plugins folder no stretch between two checks is past its bound.
func TestNoShippedPluginHasAStretchPastItsBound(t *testing.T) {
	t.Parallel()
	own := shippedIn(t, "../../../plugins")
	if len(own) == 0 {
		t.Fatal("no module under plugins/; want the shipped ones")
	}
	for name, wasm := range own {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			withinItsStretches(t, wasm)
		})
	}
}
