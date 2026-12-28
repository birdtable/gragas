package plugin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheSameBytesAreCompiledOnceAtATime: with two turns free, a compile of
// bytes another compile has waits, holding no turn; what the first left says
// how it ends.
func TestTheSameBytesAreCompiledOnceAtATime(t *testing.T) {
	t.Parallel()
	rt, wasi := underCompiler(t)
	wasm := wasiMod(1, nil).bytes()
	refusal := errors.New("over its time")
	for _, row := range []struct {
		name string
		then func(h *Host, cancel context.CancelFunc, done func())
		want error
	}{
		{"the first ended", func(_ *Host, _ context.CancelFunc, done func()) { done() }, nil},
		{"the first was refused for time", func(h *Host, _ context.CancelFunc, done func()) {
			h.stop(wasm, refusal)
			done()
		}, refusal},
		{"the waiter's context ended", func(_ *Host, cancel context.CancelFunc, _ func()) { cancel() }, context.Canceled},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				h := &Host{turn: make(chan struct{}, compilesAtOnce)}
				done, err := h.alone(t.Context(), wasm)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var ended bool
				var got error
				go func() {
					_, _, got = h.inTurn(ctx, rt, wasi, wasm)
					ended = true
				}()
				synctest.Wait()
				if ended || len(h.turn) != 0 {
					t.Fatalf("beside the first compile: ended %t with %v, %d turns held; want it waiting with none", ended, got, len(h.turn))
				}
				row.then(h, cancel, done)
				synctest.Wait()
				if !ended || !errors.Is(got, row.want) {
					t.Errorf("the waiter: ended %t with %v; want %v", ended, got, row.want)
				}
				if errors.Is(row.want, context.Canceled) {
					done()
					if _, _, err := h.inTurn(t.Context(), rt, wasi, wasm); err != nil {
						t.Errorf("the compile after the waiter left = %v; want it compiled", err)
					}
				}
			})
		})
	}
}

// TestCallsRunWhileTheSameBytesAreCompiledAgain: calls of an opened module
// end as they should while its bytes are compiled again beside them.
func TestCallsRunWhileTheSameBytesAreCompiledAgain(t *testing.T) {
	t.Parallel()
	module := stateful().bytes()
	r := newRig(t, manifestOf(t, module), module)
	r.host.turn = make(chan struct{}, compilesAtOnce)
	first, err := r.host.Try(t.Context(), plugin.Tool{}, module)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	_, want := first.Raw(t.Context(), nil)
	var all sync.WaitGroup
	for range 4 {
		all.Go(func() {
			for range 3 {
				if _, err := first.Raw(t.Context(), nil); (err == nil) != (want == nil) {
					t.Errorf("a call beside a compile = %v; want %v", err, want)
				}
			}
		})
		all.Go(func() {
			again, err := r.host.Try(t.Context(), plugin.Tool{}, module)
			if err != nil {
				t.Error(err)
				return
			}
			if err := again.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
}
