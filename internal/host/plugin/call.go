package plugin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/sys"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// opened is one plugin the host opened: its manifest, as judged, and its
// module, compiled once, at its first call or ahead of it (Host.compileAhead).
// Each call is a fresh instance of the module.
type opened struct {
	host     *Host
	opened   context.Context
	manifest plugin.Tool
	closed   atomic.Bool
	// sum is the manifest's digest of the module, by which the host holds its
	// compiled copy, and size the length of the module's bytes.
	sum  string
	size int
	// answers is what Keeping gave it, nil for none, under the host's mu.
	answers port.Answers

	// mu is held over the compile, and taken before the host's. wasm is the
	// module's bytes until it has been refused; rt, cm, least and
	// held are set by a compile and read after it, and refused is a module's
	// refusal.
	mu      sync.Mutex
	wasm    []byte
	refused error
	rt      wazero.Runtime
	cm      wazero.CompiledModule
	least   int
	held    bool
	// every is the module compiled with a listener on every function, nil
	// until a call first needs it (everyFrame). It is set under the host's
	// turn and mu.
	every wazero.CompiledModule
}

// everyFrame is o's module compiled with a listener on every function, which
// counts a call's depth exactly: compiled at the first call that needs it, in
// a turn of the host's and under a compile's own deadline, once however many
// calls need it side by side, each of which waits for no longer than its ctx.
// A compile that failed is not kept.
func (o *opened) everyFrame(ctx context.Context) (wazero.CompiledModule, error) {
	if cm, err := o.keptEvery(); cm != nil || err != nil {
		return cm, err
	}
	done, err := o.host.takeTurn(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	if cm, err := o.keptEvery(); cm != nil || err != nil {
		return cm, err
	}
	o.host.compiles++
	cm, err := compileWithin(ctx, o.rt, o.wasm, o.host.timeLimit())
	switch {
	case ctx.Err() != nil && err != nil:
		return nil, ctx.Err()
	case err != nil:
		return nil, fmt.Errorf("the module could not be compiled to count every frame of a call: %w", err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed.Load() {
		return nil, errors.Join(errPluginClosed, cm.Close(context.WithoutCancel(ctx)))
	}
	o.every = cm
	return cm, nil
}

// keptEvery is the copy everyFrame kept, nil for none, and errPluginClosed
// once o is closed.
func (o *opened) keptEvery() (wazero.CompiledModule, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed.Load() {
		return nil, errPluginClosed
	}
	return o.every, nil
}

// ready compiles the module of an installed plugin at its first call, and
// names the plugin in a refusal. A ctx that ended is its own error.
func (o *opened) ready(ctx context.Context) error {
	o.mu.Lock()
	compiled := o.cm != nil
	o.mu.Unlock()
	if compiled {
		return nil
	}
	err := o.compile(ctx)
	switch {
	case err == nil:
		o.host.hold(o)
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return fmt.Errorf("the plugin %s %s could not be opened: %w", o.manifest.Name, o.manifest.Version, notCompiled{err})
}

// readyThenAhead is ready, and then the start of what is compiled ahead.
func (o *opened) readyThenAhead(ctx context.Context) error {
	if err := o.ready(ctx); err != nil {
		return err
	}
	o.host.compileAhead(ctx)
	return nil
}

// notCompiled is why a module did not compile at its first call, in its own
// words. It matches port.ErrNotCompiled.
type notCompiled struct{ error }

func (e notCompiled) Unwrap() error { return e.error }

func (notCompiled) Is(target error) bool { return target == port.ErrNotCompiled }

var _ port.Plugin = (*opened)(nil)

// errPluginClosed is what a call answers once its plugin is closed.
var errPluginClosed = errors.New("the plugin is closed")

func (o *opened) Manifest() plugin.Tool { return o.manifest }

func (o *opened) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	return o.plan(ctx, in, nil)
}

func (o *opened) plan(ctx context.Context, in plugin.PlanRequest, kept port.Answers) (plugin.PlanResponse, error) {
	return keptAnswer(ctx, o, plugin.OpPlan, in.ToCanon(), from{kept, scratchOf(in.Scratch)}, func(out []byte) (plugin.PlanResponse, error) {
		return o.host.cfg.Codec.DecodePlan(out, in.Round, grants(o.manifest))
	})
}

func (o *opened) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return o.entries(ctx, in, nil)
}

func (o *opened) entries(ctx context.Context, in plugin.EntriesRequest, kept port.Answers) (plugin.EntriesResponse, error) {
	return keptAnswer(ctx, o, plugin.OpEntries, in.ToCanon(), from{kept, scratchOf(in.Scratch)}, o.host.cfg.Codec.DecodeEntries)
}

func (o *opened) Findings(ctx context.Context, in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
	return answer(ctx, o, plugin.OpFindings, in.ToCanon(), o.host.cfg.Codec.DecodeFindings)
}

func (o *opened) Rank(ctx context.Context, in plugin.RankRequest) (plugin.RankResponse, error) {
	return answer(ctx, o, plugin.OpRank, in.ToCanon(), func(out []byte) (plugin.RankResponse, error) {
		return o.host.cfg.Codec.DecodeRank(out, len(in.Pairs))
	})
}

// onlyAListItWasToldOf is err, a build's, made the fault of a broken answer
// where it lists its refusals and the request did not say refusal-list.
func (o *opened) onlyAListItWasToldOf(err error) error {
	if ce, ok := errors.AsType[*plugin.CallError](err); ok {
		if fault, untold := ce.Untold(o.host.cfg.Features); untold {
			return &fault
		}
	}
	return err
}

func (o *opened) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	return o.build(ctx, in, nil)
}

func (o *opened) build(ctx context.Context, in plugin.BuildRequest, kept port.Answers) (plugin.BuildResponse, error) {
	mark := ""
	if in.Mark != nil {
		mark = *in.Mark
	}
	return keptAnswer(ctx, o, plugin.OpBuild, in.ToCanon(), from{kept: kept}, func(out []byte) (plugin.BuildResponse, error) {
		res, err := o.host.cfg.Codec.DecodeBuild(out, mark)
		return res, o.onlyAListItWasToldOf(err)
	})
}

func (o *opened) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	return o.compare(ctx, in, nil)
}

func (o *opened) compare(ctx context.Context, in plugin.CompareRequest, kept port.Answers) (plugin.CompareResponse, error) {
	return keptAnswer(ctx, o, plugin.OpCompare, in.SentTo(o.manifest.Needs).ToCanon(), from{kept: kept}, func(data []byte) (plugin.CompareResponse, error) {
		out, err := o.host.cfg.Codec.DecodeCompare(data)
		if err != nil {
			return out, fmt.Errorf("%w", err)
		}
		if err := out.HeldTo(o.manifest.Needs); err != nil {
			return plugin.CompareResponse{}, fmt.Errorf("%w", err)
		}
		return out, nil
	})
}

// scratchOf is the scratch folder a request names, "" for none.
func scratchOf(dir *string) string {
	if dir == nil {
		return ""
	}
	return *dir
}

// fromKept is an opened plugin whose plan, entries, compare and build are
// answered from kept where it has the answer. Findings, rank, report and
// comments are asked of the module.
type fromKept struct {
	*opened
	kept port.Answers
}

var _ port.Keeper = (*opened)(nil)

// Keeping is o answering from a (port.Keeper).
func (o *opened) Keeping(a port.Answers) port.Keeper {
	o.host.mu.Lock()
	defer o.host.mu.Unlock()
	o.answers = a
	return fromKept{o, a}
}

func (k fromKept) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	return k.plan(ctx, in, k.kept)
}

func (k fromKept) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return k.entries(ctx, in, k.kept)
}

func (k fromKept) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	return k.compare(ctx, in, k.kept)
}

func (k fromKept) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	return k.build(ctx, in, k.kept)
}

func (o *opened) Report(ctx context.Context, in plugin.ReportRequest) (plugin.ReportResponse, error) {
	return answer(ctx, o, plugin.OpReport, in.ToCanon(), o.host.cfg.Codec.DecodeReport)
}

func (o *opened) Comments(ctx context.Context, in plugin.CommentsRequest) (plugin.CommentsResponse, error) {
	return answer(ctx, o, plugin.OpComments, in.ToCanon(), o.host.cfg.Codec.DecodeComments)
}

// answer is one call of op with body, its answer read by decode, the codec's;
// a refusal of the call or of the codec is passed on as it is.
func answer[T any](ctx context.Context, o *opened, op plugin.Op, body canon.Value, decode func([]byte) (T, error)) (T, error) {
	return keptAnswer(ctx, o, op, body, from{}, decode)
}

// from is where a call's answer may be found kept: nowhere when kept is nil.
// scratch is the request's scratch folder (port.Answers).
type from struct {
	kept    port.Answers
	scratch string
}

// keptAnswer is answer, taken from kept in place of the module where kept has
// one. A kept answer is read by decode as a live one is, and only an answer
// decode passes is kept. No module is compiled for a kept one.
func keptAnswer[T any](ctx context.Context, o *opened, op plugin.Op, body canon.Value, at from, decode func([]byte) (T, error)) (T, error) {
	var none T
	req, err := o.request(ctx, op, body)
	if err != nil {
		return none, err
	}
	if at.kept != nil {
		if out, ok := at.kept.Kept(o.manifest, req, at.scratch); ok {
			return decode(out)
		}
	}
	out, err := o.call(ctx, req, func() Call { return o.told(op, body, req, at.scratch) })
	if err != nil {
		return none, err
	}
	got, err := decode(out)
	if err == nil && at.kept != nil {
		at.kept.Keep(o.manifest, req, at.scratch, out)
	}
	return got, err
}

// Close frees the compiled module, under the context it was opened in, with
// its end cut off, unless the host holds it (hold). A call after it is an error.
func (o *opened) Close() error {
	if o.closed.Swap(true) {
		return nil
	}
	o.host.notAhead(o)
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cm == nil || o.held {
		return nil
	}
	err := o.cm.Close(o.opened)
	if o.every != nil {
		err = errors.Join(err, o.every.Close(o.opened))
	}
	if err != nil {
		return fmt.Errorf("close compiled module: %w", err)
	}
	return nil
}

// grants is the ids of m's programs, the grants a plan's step may name.
func grants(m plugin.Tool) []string {
	ids := make([]string, 0, len(m.Programs))
	for _, p := range m.Programs {
		switch {
		case p.Found != nil:
			ids = append(ids, p.Found.ID)
		case p.At != nil:
			ids = append(ids, p.At.ID)
		case p.Script != nil:
			ids = append(ids, p.Script.ID)
		}
	}
	return ids
}

// request writes the request of op with body through the codec, which refuses
// one over its cap. On a ctx that has ended, or a closed plugin, it writes
// none.
func (o *opened) request(ctx context.Context, op plugin.Op, body canon.Value) ([]byte, error) {
	if o.closed.Load() {
		return nil, errPluginClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	obj, ok := body.(canon.Object)
	if !ok {
		return nil, fmt.Errorf("the %s request is no object", op)
	}
	req, err := o.host.cfg.Codec.EncodeRequest(plugin.Request{Features: o.host.cfg.Features, Op: op, Body: obj})
	if err != nil {
		return nil, fmt.Errorf("codec encode request: %w", err)
	}
	return req, nil
}

// call runs one instance of the module on req, a request, and answers what the
// module wrote to stdout. No call is retried. A call on a ctx that has ended is
// the ctx's own error, and runs nothing. told is the call as CallDone is told of
// it, asked for only where it is. Once the module is ready, the others the host
// has opened are compiled beside the call.
func (o *opened) call(ctx context.Context, req []byte, told func() Call) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return timed(o.host.cfg.Clock, o.host.cfg.CallDone, told, func() error { return o.readyThenAhead(ctx) }, func() ([]byte, error) {
		return run(ctx, callsWithin(o.host.cfg.TimeLimit), o.rt, o.cm, o.least, input{stdin: req, say: o.host.cfg.Say, every: o.everyFrame})
	})
}

// timed readies the module, runs call and answers what it answered; a module
// that is refused is the refusal, and nothing runs. With done set, it tells
// done of the call, with how long it waited for the module and how long it
// took by clock, whatever call answered; with none, it reads no clock and
// asks for no told.
func timed(clock port.Clock, done func(Call), told func() Call, ready func() error, call func() ([]byte, error)) ([]byte, error) {
	if done == nil {
		if err := ready(); err != nil {
			return nil, err
		}
		return call()
	}
	asked := clock.Now()
	if err := ready(); err != nil {
		return nil, err
	}
	start := clock.Now()
	out, err := call()
	end := clock.Now()
	c := told()
	c.Module, c.Took = start.Sub(asked), end.Sub(start)
	done(c)
	return out, err
}

// told is the call of op with body, written as req, as CallDone is told of it,
// with no time yet.
func (o *opened) told(op plugin.Op, body canon.Value, req []byte, scratch string) Call {
	c := Call{Plugin: o.manifest.Name, Op: op, Round: -1, Request: requestDigest(req, scratch), Bytes: len(req)}
	obj, ok := body.(canon.Object)
	if !ok {
		return c
	}
	if target, ok := obj["target"].(canon.String); ok {
		c.Target = string(target)
	}
	if round, ok := obj["round"].(canon.Int); ok {
		c.Round = int(round)
	}
	return c
}

// requestDigest is the digest of req, which the codec wrote in canonical form,
// with the path of scratch, where it is set, as one word wherever a string
// holds it; "" for a req that has no digest.
func requestDigest(req []byte, scratch string) string {
	if scratch != "" {
		named, err := canon.Encode(canon.String(scratch), canon.Canonical)
		if err != nil {
			return ""
		}
		req = bytes.ReplaceAll(req, bytes.Trim(named, `"`), []byte("<scratch>"))
	}
	v, err := canon.Decode(req)
	if err != nil {
		return ""
	}
	d, err := canon.DigestOf(v)
	if err != nil {
		return ""
	}
	return d.String()
}

// limited is what makes one call's context: within, the one place the
// limits are installed, under the host's time limit; run takes it as an
// argument so that a test can plant a call without them and see its rows go
// red.
type limited func(context.Context) (context.Context, context.CancelFunc, *memory)

// input is what a call is given: the request on its stdin, and what is laid
// on a crash's log before it is cut.
type input struct {
	stdin []byte
	say   func(log string) string
	// every is the module with a listener on every function, asked for where a
	// call ends for a depth that may be over the real one; nil runs none
	// again.
	every func(context.Context) (wazero.CompiledModule, error)
}

// run is one call: a fresh instance of cm, with
// stdin the request, stdout the answer and stderr a log, and nothing else: no
// argument, no environment variable, no folder, no socket, wazero's fixed
// clocks in place of the system's and its fixed random source. So one request
// to one module has one answer, which a check may keep (port.Answers): a clock,
// random source, variable or folder that differed between runs would have to be
// part of the key it is kept under. The instance is
// closed when run returns, so nothing of it is seen by another call. It is
// held to the limits of limit and ResponseLimit, and the answer is the
// module's only when it exits with code 0.
//
// Where cm has functions with no listener, a call's depth is counted over, and
// a call ended for it is run once more by in.every, which counts every frame:
// that run's answer or end is the call's. Nothing of the first run is kept,
// and no third run follows. The second is a fresh instance with what the first
// left of its time, so both share one time limit; the compile in.every may
// make has its own deadline, outside it.
//
// A module whose memory is least bytes past MemoryLimit is refused as over
// memory before it is instantiated: wazero v1.12.0 slices the allocator's
// answer to the least size unchecked (internal/wasm/memory.go), so a refusal
// there would end the program, not the call.
func run(ctx context.Context, limit limited, rt wazero.Runtime, cm wazero.CompiledModule, least int, in input) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if least > MemoryLimit {
		return nil, &plugin.LimitError{What: plugin.LimitMemory, Size: least, Cap: MemoryLimit}
	}
	callCtx, cancel, mem := limit(ctx)
	defer cancel()
	out, err := once(ctx, callCtx, rt, cm, mem, in)
	past, ok := callCtx.Value(pastKey{}).(*bool)
	// A call ended for its depth is a crash: every other end ended reads first
	// is another error.
	if in.every == nil || !ok || !*past || !errors.Is(err, port.ErrTrap) {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline, limited := callCtx.Deadline()
	left := time.Until(deadline)
	every, err := in.every(ctx)
	if err != nil {
		return nil, err
	}
	next, stop, mem := limit(ctx)
	defer stop()
	if limited {
		var cut context.CancelFunc
		next, cut = context.WithTimeout(next, left)
		defer cut()
	}
	return once(ctx, next, rt, every, mem, in)
}

// once is one instance of cm run under callCtx, whose memory is mem.
func once(ctx, callCtx context.Context, rt wazero.Runtime, cm wazero.CompiledModule, mem *memory, in input) ([]byte, error) {
	out := &capped{limit: ResponseLimit}
	log := &capped{limit: LogLimit, cut: true, say: in.say}
	cfg := wazero.NewModuleConfig().
		WithName("").
		WithStdin(bytes.NewReader(in.stdin)).
		WithStdout(out).
		WithStderr(log).
		WithStartFunctions()
	mod, err := instantiated(callCtx, rt, cm, cfg)
	if err == nil {
		_, err = mod.ExportedFunction("_start").Call(callCtx)
		err = errors.Join(err, mod.Close(context.WithoutCancel(ctx)))
	} else {
		mem.Free() // no module to close, and wazero frees none it did not make
	}
	if err := ended(ctx, callCtx, err, mem, out, log); err != nil {
		return nil, err
	}
	return out.buf.Bytes(), nil
}

// instantiated is rt's InstantiateModule, with a panic of wazero's there
// answered as an error, which ended reads as it reads any other: the plugin's
// crash.
func instantiated(ctx context.Context, rt wazero.Runtime, cm wazero.CompiledModule, cfg wazero.ModuleConfig) (mod api.Module, err error) {
	defer func() {
		if p := recover(); p != nil {
			mod, err = nil, fmt.Errorf("instantiating the module panicked: %v", p)
		}
	}()
	mod, err = rt.InstantiateModule(ctx, cm, cfg)
	return mod, errors.Join(err) // the same words, and an exit is still found in it
}

// ended is the error of a call that ran with err, or nil for one that exited
// with code 0, read in this order: the caller's ctx ended, which is its own
// error; the response went past its limit; the allocator refused a grow, which
// is over memory whatever the module did after; the call's time ran out; and
// any other end, a trap or an exit with another code, which is port.ErrTrap
// with the end of the log, shown.
func ended(ctx, callCtx context.Context, err error, mem *memory, out, log *capped) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	switch {
	case out.size > out.limit:
		return &plugin.LimitError{What: plugin.LimitResponse, Size: out.size, Cap: out.limit}
	case mem.refused > 0:
		return &plugin.LimitError{What: plugin.LimitMemory, Size: mem.refused, Cap: MemoryLimit}
	case errors.Is(callCtx.Err(), context.DeadlineExceeded):
		return &plugin.LimitError{What: plugin.LimitTime}
	case err == nil:
		return nil
	}
	if exit, ok := errors.AsType[*sys.ExitError](err); ok && exit.ExitCode() == 0 {
		return nil
	}
	return &crash{why: err.Error(), log: string(log.tail())}
}

// crash is a module that crashed or left with another code than 0: it matches
// port.ErrTrap. The plugin was told its scratch folder, and its log can name
// it, so the parts are kept apart for a caller that says them another way.
type crash struct{ why, log string }

func (e *crash) Error() string { return e.Crashed(func(part string) string { return part }) }

// Crashed is the error's sentence with each part as say answers it, shown.
func (e *crash) Crashed(say func(part string) string) string {
	return port.ErrTrap.Error() + ": " + plugin.Shown(say(e.why)) + "; its log ends " + plugin.Shown(say(e.log))
}

func (e *crash) Is(target error) bool { return target == port.ErrTrap }

// capped is a writer that keeps at most limit bytes and counts every byte it
// was handed. Past its limit it refuses the write, or, when cut, keeps the
// first limit bytes and drops the rest.
type capped struct {
	buf   bytes.Buffer
	limit int
	cut   bool
	size  int
	// say is what tail lays on the kept bytes before it leaves the front off.
	say func(log string) string
}

// errOverLimit is what a write past a stream's limit answers the module.
var errOverLimit = errors.New("past the stream's limit")

func (c *capped) Write(p []byte) (int, error) {
	c.size += len(p)
	room := c.limit - c.buf.Len()
	if len(p) <= room {
		n, err := c.buf.Write(p)
		if err != nil {
			return n, fmt.Errorf("buffer write: %w", err)
		}
		return n, nil
	}
	if !c.cut {
		return 0, errOverLimit
	}
	c.buf.Write(p[:max(room, 0)])
	return len(p), nil
}

// tailSize is how much of the end of a log a crash's error shows.
const tailSize = 400

// tail is the end of what was kept, at most tailSize bytes. No word of a log
// that was cut is shown in part: where bytes past the limit were dropped the
// last word is left out, and where the front is left off the tail begins after
// the first white space. With no white space in what is left it is empty. say
// is laid on what was kept before the front is left off, so a listed name of
// several words is found whole.
func (c *capped) tail() []byte {
	b := c.buf.Bytes()
	if c.size > len(b) {
		b = b[:max(bytes.LastIndexFunc(b, unicode.IsSpace), 0)]
	}
	if c.say != nil && len(b) > 0 {
		b = []byte(c.say(string(b)))
	}
	if len(b) <= tailSize {
		return b
	}
	b = b[len(b)-tailSize:]
	i := bytes.IndexFunc(b, unicode.IsSpace)
	if i < 0 {
		return nil
	}
	return bytes.TrimLeftFunc(b[i:], unicode.IsSpace)
}
