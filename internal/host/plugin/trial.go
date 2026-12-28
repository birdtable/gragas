package plugin

import (
	"context"
	"errors"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// Try is the module wasm of a bundle under test (gragas plugin test), held to
// what a plugin's module is by the same code that holds an installed one at
// Open: the host's one runtime, compile (C5) and, at every call, run with
// callContext's limits. It reads no lock and asks no digest and no approval:
// the bundle's checks judge it, and nothing a trial answers is run, since
// this package runs no step. m is the manifest the caller read, the grants a
// plan's step is held to. A module it refuses matches port.ErrModule and none
// of its code has run; a ctx that ended is its own error. A module past the
// bundle's module bound (pluginbundle.DefaultBounds) is refused before it is
// compiled, as Open's never reaches the compiler: Open's bytes come from a
// read held to that bound, and Try's from whoever calls it.
func (h *Host) Try(ctx context.Context, m plugin.Tool, wasm []byte) (port.Trial, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if most := pluginbundle.DefaultBounds().Module; int64(len(wasm)) > most {
		return nil, fmt.Errorf("%w: it is %d bytes, past the %d a module may hold", port.ErrModule, len(wasm), most)
	}
	o, err := h.compiled(ctx, m, wasm)
	if err != nil {
		return nil, err
	}
	return &trial{opened: o}, nil
}

// compiled is wasm compiled in the host's runtime and held by compile, as
// the plugin of manifest m: what Open answers once the bundle is judged and
// approved, and Try at once.
func (h *Host) compiled(ctx context.Context, m plugin.Tool, wasm []byte) (*opened, error) {
	rt, wasi, err := h.runtime(ctx)
	if err != nil {
		return nil, err
	}
	cm, least, err := h.inTurn(ctx, rt, wasi, wasm)
	if err != nil {
		return nil, err
	}
	return &opened{host: h, rt: rt, cm: cm, least: least, opened: context.WithoutCancel(ctx), manifest: m}, nil
}

// turns is how many modules a host compiles at once on procs processors: as
// many as give each compile its compileWorkers, one at the least and
// compilesAtOnce at the most.
func turns(procs int) int { return max(1, min(compilesAtOnce, procs/compileWorkers)) }

// inTurn is compile, turns modules of the host at once at most, since each may
// take compileWorkers cores and its own memory, and its deadline, the host's
// TimeLimit, starts when its turn does. The same bytes are compiled once at a
// time (alone). A module the deadline stopped is refused from then on for as
// long as the host lasts, which is one command: a compile is not kept, so it
// would take that long again.
func (h *Host) inTurn(ctx context.Context, rt wazero.Runtime, wasi map[string]api.FunctionDefinition, wasm []byte) (wazero.CompiledModule, int, error) {
	done, err := h.alone(ctx, wasm)
	if err != nil {
		return nil, 0, err
	}
	defer done()
	if err := h.stopped(wasm); err != nil {
		return nil, 0, err
	}
	select {
	case h.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	defer func() { <-h.turn }()
	limit := h.cfg.TimeLimit
	if limit == 0 {
		limit = TimeLimit
	}
	cm, least, err := compile(ctx, rt, wasi, wasm, limit)
	if over := (*plugin.LimitError)(nil); errors.As(err, &over) && over.What == plugin.LimitTime {
		h.stop(wasm, err)
	}
	return cm, least, err
}

// alone waits until no other compile of wasm runs, and answers the func that
// ends this one's hold, or the error of a ctx that ended first. wazero keeps one
// compiled module for the same bytes, and a second compile of them beside the
// first writes that module's listeners anew with no lock, while an instance may
// be running on them.
func (h *Host) alone(ctx context.Context, wasm []byte) (func(), error) {
	for {
		h.mu.Lock()
		other, running := h.compiling[string(wasm)]
		if !running {
			if h.compiling == nil {
				h.compiling = map[string]chan struct{}{}
			}
			ended := make(chan struct{})
			h.compiling[string(wasm)] = ended
			h.mu.Unlock()
			return func() {
				h.mu.Lock()
				defer h.mu.Unlock()
				delete(h.compiling, string(wasm))
				close(ended)
			}, nil
		}
		h.mu.Unlock()
		select {
		case <-other:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// stopped is the refusal a deadline left of wasm, nil for none.
func (h *Host) stopped(wasm []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.slow[string(wasm)]
}

// stop keeps err as the refusal of wasm.
func (h *Host) stop(wasm []byte, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.slow == nil {
		h.slow = map[string]error{}
	}
	h.slow[string(wasm)] = err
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
	return run(ctx, callsWithin(t.host.cfg.TimeLimit), t.rt, t.cm, t.least, input{stdin: request, say: t.host.cfg.Say})
}
