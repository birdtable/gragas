package plugin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// refusedMemory is a system that gives the compiler no executable memory, as
// wazero answers one: a panic as the runtime is made.
func refusedMemory() wazero.RuntimeConfig {
	panic("mmap: operation not permitted")
}

// TestAHostTheSystemRefusesTheCompilerRunsTheInterpreter: a host whose
// runtime cannot be made with the compiler makes it with the interpreter, says
// so once however many plugins it opens, with the cause, and calls them.
func TestAHostTheSystemRefusesTheCompilerRunsTheInterpreter(t *testing.T) {
	t.Parallel()
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	var said []error
	r.host.compiler, r.host.cfg.Interpreting = refusedMemory, func(cause error) { said = append(said, cause) }
	if err := r.host.Compile(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		p, err := r.open(t)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Entries(t.Context(), plugin.EntriesRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := engineOf(r.host.rt); got != interpreterPkg {
		t.Errorf("the runtime runs on %s; want %s", got, interpreterPkg)
	}
	if len(said) != 1 || !strings.Contains(said[0].Error(), "mmap: operation not permitted") {
		t.Errorf("the host said %v as it took the interpreter; want the cause, once", said)
	}
}

// TestAHostNobodyAskedRunsTheInterpreterAndSaysNothing: a host that was not
// asked for the compiler runs the interpreter, never makes a compiler's
// runtime and says no cause, and once it has opened a plugin the compiler can
// be asked for no more.
func TestAHostNobodyAskedRunsTheInterpreterAndSaysNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	var said []error
	r.host.compiler, r.host.cfg.Interpreting = refusedMemory, func(cause error) { said = append(said, cause) }
	if _, err := r.open(t); err != nil {
		t.Fatal(err)
	}
	if got := engineOf(r.host.rt); got != interpreterPkg {
		t.Errorf("the runtime runs on %s; want %s", got, interpreterPkg)
	}
	if len(said) != 0 {
		t.Errorf("the host said %v; want nothing", said)
	}
	if err := r.host.Compile(); !errors.Is(err, errPicked) {
		t.Errorf("Compile after an Open = %v; want %v", err, errPicked)
	}
}

// refusing is a runtime whose compiles fail: every one, as where the system
// refuses the compiler its memory at the end of a compile, or every one but
// probe's, as for a module that does not compile. With late, probe's compile
// ends only when its context does, and fails.
type refusing struct {
	wazero.Runtime
	probeToo, panics, late bool
}

// CompileModule fails as r says, and otherwise compiles.
func (r refusing) CompileModule(ctx context.Context, wasm []byte) (wazero.CompiledModule, error) {
	if r.late && string(wasm) == probe {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if !r.probeToo && string(wasm) == probe {
		return r.Runtime.CompileModule(ctx, wasm)
	}
	if r.panics {
		panic("mprotect: permission denied")
	}
	return nil, errors.New("mprotect: permission denied")
}

// TestARefusedCompileIsNotThePluginsFault: a compile that fails, or panics,
// where probe fails too is not the module's refusal, and one that fails where
// probe compiles is. One whose deadline passes while probe is asked is over its
// time.
func TestARefusedCompileIsNotThePluginsFault(t *testing.T) {
	t.Parallel()
	ctx := context.WithoutCancel(t.Context())
	rt, err := started(ctx, compilerConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close(ctx) })
	for _, row := range []struct {
		name     string
		rt       refusing
		theirOwn bool
	}{
		{"the system refuses", refusing{Runtime: rt, probeToo: true}, false},
		{"the system refuses with a panic", refusing{Runtime: rt, probeToo: true, panics: true}, false},
		{"the module does not compile", refusing{Runtime: rt}, true},
		{"the module makes the compiler panic", refusing{Runtime: rt, panics: true}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			_, err := compileWithin(ctx, row.rt, echo().bytes(), TimeLimit)
			if err == nil || errors.Is(err, port.ErrModule) != row.theirOwn || errors.Is(err, port.ErrNoCompiler) == row.theirOwn {
				t.Errorf("compileWithin = %v; want port.ErrModule matched: %v, and port.ErrNoCompiler where not", err, row.theirOwn)
			}
		})
	}
	t.Run("the deadline passes while probe is asked", func(t *testing.T) {
		t.Parallel()
		_, err := compileWithin(ctx, refusing{Runtime: rt, late: true}, echo().bytes(), time.Millisecond)
		if over, is := errors.AsType[*plugin.LimitError](err); !is || over.Compiling != time.Millisecond {
			t.Errorf("compileWithin = %v; want the compile over its time", err)
		}
	})
}
