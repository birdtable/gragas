package plugin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// Try is the module wasm of a bundle under test (gragas plugin test), held to
// what a plugin's module is by the same code that holds an installed one at
// its first call: the host's one runtime, compile (C5) and, at every call, run with
// callContext's limits. It reads no lock and asks no digest and no approval:
// the bundle's checks judge it, and nothing a trial answers is run, since
// this package runs no step. m is the manifest the caller read, the grants a
// plan's step is held to. A module it refuses matches port.ErrModule and none
// of its code has run; a ctx that ended is its own error. A module past the
// bundle's module bound (pluginbundle.DefaultBounds) is refused before it is
// compiled, as Open's never reaches the compiler: Open's bytes come from a
// read held to that bound, and Try's from whoever calls it.
func (h *Host) Try(ctx context.Context, m plugin.Tool, wasm []byte) (port.Trial, error) {
	t, err := h.tried(ctx, m, wasm)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// tried is Try's module, compiled in h.
func (h *Host) tried(ctx context.Context, m plugin.Tool, wasm []byte) (*trial, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if most := pluginbundle.DefaultBounds().Module; int64(len(wasm)) > most {
		return nil, fmt.Errorf("%w: it is %d bytes, past the %d a module may hold", port.ErrModule, len(wasm), most)
	}
	o := &opened{host: h, opened: context.WithoutCancel(ctx), manifest: m, wasm: wasm}
	if err := o.compile(ctx); err != nil {
		return nil, err
	}
	return &trial{opened: o}, nil
}

// compiledTrial is a trial in a host of its own, which the compiler runs and
// Close ends.
type compiledTrial struct {
	*trial
	host *Host
}

// TryCompiled is Try under the compiler, whatever engine h runs: the same
// Config, so the same limits, in a host of its own that no Compile's fall to
// the interpreter reaches. A system that refuses the compiler, its runtime or
// a compile, is port.ErrNoCompiler, and the interpreter is not run instead.
func (h *Host) TryCompiled(ctx context.Context, m plugin.Tool, wasm []byte) (port.Trial, error) {
	var cause error
	cfg := h.cfg
	cfg.Interpreting = func(err error) { cause = err }
	other := &Host{cfg: cfg, compiler: h.compiler, turn: make(chan struct{}, 1), wanted: true}
	refuse := func(err error) (port.Trial, error) {
		return nil, errors.Join(err, other.Close(context.WithoutCancel(ctx)))
	}
	if _, _, err := other.runtime(ctx); err != nil {
		return refuse(err)
	}
	if cause != nil {
		return refuse(fmt.Errorf("%w: %s", port.ErrNoCompiler, plugin.Shown(cause.Error())))
	}
	t, err := other.tried(ctx, m, wasm)
	if err != nil {
		return refuse(err)
	}
	return &compiledTrial{trial: t, host: other}, nil
}

// Close closes the trial and its host.
func (c *compiledTrial) Close() error {
	return errors.Join(c.trial.Close(), c.host.Close(c.opened.opened))
}

// compile compiles o's module in the host's runtime and holds it to what a
// plugin's module is, unless it has. A refusal is kept and answered at once by
// every later call; a ctx that ended leaves o as it was.
func (o *opened) compile(ctx context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.compiled(ctx, o.host.inTurn)
}

// compiler is compile of the host's, in a turn it waits for (inTurn) or one its
// caller has (inThisTurn).
type compiler func(ctx context.Context, rt wazero.Runtime, wasi map[string]api.FunctionDefinition, wasm []byte) (wazero.CompiledModule, int, error)

// compiled is compile by by, with o.mu held by the caller.
func (o *opened) compiled(ctx context.Context, by compiler) error {
	if o.cm != nil {
		return nil
	}
	if o.refused != nil {
		return o.refused
	}
	rt, wasi, err := o.host.runtime(ctx)
	if err != nil {
		return err
	}
	cm, least, err := by(ctx, rt, wasi, o.wasm)
	if err != nil {
		if ctx.Err() == nil {
			o.refused, o.wasm = err, nil
		}
		return err
	}
	o.rt, o.cm, o.least = rt, cm, least
	return nil
}

// inTurn is compile, one module of the host at a time, since each may take
// compileWorkers cores and its own memory, and its deadline, the host's
// TimeLimit, starts when its turn does. It is a call's: it goes before each
// module that is still to be compiled ahead, and waits for the one that runs.
func (h *Host) inTurn(ctx context.Context, rt wazero.Runtime, wasi map[string]api.FunctionDefinition, wasm []byte) (wazero.CompiledModule, int, error) {
	done, err := h.takeTurn(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer done()
	return h.inThisTurn(ctx, rt, wasi, wasm)
}

// takeTurn is the host's turn to compile, as a call waits for it (inTurn),
// and what gives it back; a ctx that ends first is its own error.
func (h *Host) takeTurn(ctx context.Context) (func(), error) {
	h.asks()
	select {
	case h.turn <- struct{}{}:
	case <-ctx.Done():
		h.asked()
		return nil, ctx.Err()
	}
	return func() {
		<-h.turn
		h.asked()
	}, nil
}

// timeLimit is the host's time limit of a call, which a compile's deadline is
// as long as.
func (h *Host) timeLimit() time.Duration {
	if h.cfg.TimeLimit == 0 {
		return TimeLimit
	}
	return h.cfg.TimeLimit
}

// inThisTurn is compile under the host's turn, which the caller has. A module
// the deadline stopped is refused at once for as long as the host lasts, which
// is one command: a compile is not kept, so it would take that long again.
func (h *Host) inThisTurn(ctx context.Context, rt wazero.Runtime, wasi map[string]api.FunctionDefinition, wasm []byte) (wazero.CompiledModule, int, error) {
	if err := h.slow[string(wasm)]; err != nil {
		return nil, 0, err
	}
	limit := h.timeLimit()
	h.compiles++
	cm, least, err := compile(ctx, rt, wasi, wasm, limit)
	if over := (*plugin.LimitError)(nil); errors.As(err, &over) && over.What == plugin.LimitTime {
		if h.slow == nil {
			h.slow = map[string]error{}
		}
		h.slow[string(wasm)] = err
	}
	return cm, least, err
}

// trial is a module under test: an opened plugin, whose typed calls are
// Open's, with a raw call beside them. Only Try makes one, so a plugin Open
// answers has no raw call.
type trial struct {
	*opened
}

var _ port.Trial = (*trial)(nil)

// Raw runs one instance of the module on request as it is, by run with
// the host's limits, as a typed call does after its codec: the request is
// the caller's, written by its own codec, which holds its size. A raw call on
// a closed trial, or on a ctx that ended, runs nothing.
func (t *trial) Raw(ctx context.Context, request []byte) ([]byte, error) {
	if t.closed.Load() {
		return nil, errPluginClosed
	}
	return run(ctx, callsWithin(t.host.cfg.TimeLimit), t.rt, t.cm, t.least, input{stdin: request, say: t.host.cfg.Say, every: t.everyFrame})
}
