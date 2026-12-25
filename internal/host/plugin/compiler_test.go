package plugin

import (
	"context"
	"reflect"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// wazevoPkg is the package of wazero's compiler engine, at the version go.mod
// pins.
const wazevoPkg = "github.com/tetratelabs/wazero/internal/engine/wazevo"

// compilerConfig is RuntimeConfig with wazero's compiler in place of the
// interpreter. It is the rows' alone: no runtime of the product is made from
// it, and every row that runs the compiler makes its runtime from this.
func compilerConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfigCompiler().
		WithCoreFeatures(api.CoreFeaturesV2 &^ api.CoreFeatureReferenceTypes).
		WithMemoryLimitPages(wasm32Pages).
		WithCloseOnContextDone(true)
}

// runtimeOf is a runtime made from config, with WASI, and what compiles m in
// it as Open does and makes one call of it under limit. The test fails at
// once when the runtime does not run on engine, so no row passes by running
// on the other one.
func runtimeOf(t *testing.T, config wazero.RuntimeConfig, engine string) func(limit limited, m mod, stdin []byte) ([]byte, *memory, error) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt := wazero.NewRuntimeWithConfig(ctx, config)
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if got := engineOf(rt); got != engine {
		t.Fatalf("the runtime runs on %s; want %s", got, engine)
	}
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		t.Fatal(err)
	}
	wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
	return func(limit limited, m mod, stdin []byte) ([]byte, *memory, error) {
		t.Helper()
		cm, least, err := compile(ctx, rt, wasi, m.bytes())
		if err != nil {
			return nil, nil, err
		}
		var mem *memory
		seen := func(ctx context.Context) (context.Context, context.CancelFunc, *memory) {
			ctx, cancel, got := limit(ctx)
			mem = got
			return ctx, cancel, got
		}
		out, err := run(ctx, seen, rt, cm, least, input{stdin: stdin})
		return out, mem, err
	}
}

// engineOf is the package of the engine rt runs on, read from its fields.
func engineOf(rt wazero.Runtime) string {
	engine := reflect.ValueOf(rt).Elem().FieldByName("store").Elem().FieldByName("Engine").Elem().Type()
	if engine.Kind() == reflect.Pointer {
		engine = engine.Elem()
	}
	return engine.PkgPath()
}

// mode is one way a runtime runs a module.
type mode struct {
	name   string
	config func() wazero.RuntimeConfig
	engine string
}

// modes is both ways: the product's, and the compiler.
func modes() []mode {
	return []mode{
		{"interpreter", RuntimeConfig, interpreterPkg},
		{"compiler", compilerConfig, wazevoPkg},
	}
}
