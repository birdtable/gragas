package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/tetratelabs/wazero"
)

// The trial of condition 6: a system that refuses wazero's compiler gets the
// interpreter, never a panic. Only the rows pick between the two; no runtime
// of the product is made this way.

// picked is a runtime that compiled wasm, made from the compiler's config, or
// from RuntimeConfig where the compiler's ends in a panic or an error, with
// what refused it.
func picked(ctx context.Context, wasm []byte) (wazero.Runtime, wazero.CompiledModule, error, error) {
	rt, cm, refused := tried(ctx, compilerConfig(), wasm)
	if refused == nil {
		return rt, cm, nil, nil
	}
	rt, cm, err := tried(ctx, RuntimeConfig(), wasm)
	return rt, cm, refused, err
}

// tried makes a runtime of config and compiles wasm in it, and answers a panic
// of either as an error.
func tried(ctx context.Context, config wazero.RuntimeConfig, wasm []byte) (rt wazero.Runtime, cm wazero.CompiledModule, err error) {
	defer func() {
		if p := recover(); p != nil {
			e, ok := p.(error)
			if !ok {
				e = fmt.Errorf("%v", p)
			}
			rt, cm, err = nil, nil, fmt.Errorf("it panicked: %w", e)
		}
	}()
	rt = wazero.NewRuntimeWithConfig(ctx, config)
	cm, err = rt.CompileModule(listened(ctx), wasm)
	return rt, cm, err
}

// answersOn picks a runtime for a module of one function that does nothing,
// calls it, and fails unless it answered on engine. It answers what refused the
// compiler, or nil.
func answersOn(t *testing.T, engine string) error {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	m := mod{types: []fnType{{}}, funcs: []fn{{typ: 0}}, exports: []export{{name: "ok", kind: exportFunc, index: 0}}}
	rt, cm, why, err := picked(ctx, m.bytes())
	if err != nil {
		t.Fatalf("picking a runtime = %v, after the compiler's %v", err, why)
	}
	defer func() { _ = rt.Close(ctx) }()
	t.Logf("the compiler was refused by: %v", why)
	if got := engineOf(rt); got != engine {
		t.Errorf("the runtime picked runs on %s, the compiler refused by %v; want %s", got, why, engine)
	}
	inst, err := rt.InstantiateModule(ctx, cm, wazero.NewModuleConfig())
	if err != nil {
		t.Fatal(err)
	}
	callCtx, cancel, _ := callContext(ctx)
	defer cancel()
	if _, err := inst.ExportedFunction("ok").Call(callCtx); err != nil {
		t.Errorf("a call of the runtime picked = %v; want an answer", err)
	}
	return why
}

// TestASystemThatAllowsTheCompilerGetsIt: the neighbour of the refused row,
// with nothing refused.
func TestASystemThatAllowsTheCompilerGetsIt(t *testing.T) {
	t.Parallel()
	if why := answersOn(t, wazevoPkg); why != nil {
		t.Errorf("the compiler was refused by %v; want it allowed", why)
	}
}

// answeredRefused is what the refused row logs once a call is answered under
// the refusal.
const answeredRefused = "answered with the compiler refused"

// TestASystemThatRefusesTheCompilerGetsTheInterpreter: a system that refuses
// the process new executable memory, as a unit with MemoryDenyWriteExecute
// does, gets the interpreter and an answer, and what refused the compiler is a
// permission error. The system does the refusing, so it asserts only when
// -test.run names it alone, as a hosted step inside such a unit does.
func TestASystemThatRefusesTheCompilerGetsTheInterpreter(t *testing.T) {
	t.Parallel()
	if !slices.Contains(os.Args, "-test.run=^"+t.Name()+"$") {
		t.Logf("NOT RUN: nothing is asserted unless -run is ^%s$, in a unit that refuses executable memory", t.Name())
		return
	}
	why := answersOn(t, interpreterPkg)
	if !errors.Is(why, os.ErrPermission) {
		t.Errorf("the compiler was refused by %v; want a permission error", why)
	}
	if !t.Failed() {
		t.Log(answeredRefused)
	}
}
