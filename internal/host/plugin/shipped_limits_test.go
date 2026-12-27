package plugin

import (
	"context"
	"io/fs"
	"os"
	"testing"

	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// TestNoLimitRefusesAShippedPlugin: every module of gragas's own plugins
// folder passes each limit that is held before a call: the passes over its
// bytes, its compile within shippedCompile and the memory it starts with. No
// code of a module runs. The released plugins are in .gragas/limit-modules only
// while gragas-dev plugin-limits runs, which puts them there and demands each.
func TestNoLimitRefusesAShippedPlugin(t *testing.T) {
	t.Parallel()
	own := shippedIn(t, "../../../plugins")
	if len(own) == 0 {
		t.Fatal("no module under plugins/; want the shipped ones")
	}
	for name, wasm := range own {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			opensUnderTheLimits(t, wasm)
		})
	}
	for name, wasm := range shippedIn(t, "../../../.gragas/limit-modules") {
		t.Run("released/"+name, func(t *testing.T) {
			t.Parallel()
			opensUnderTheLimits(t, wasm)
		})
	}
}

// shippedIn is the modules under dir, laid out as plugins is, by their paths;
// a folder that is not there holds none.
func shippedIn(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	under := os.DirFS(dir)
	names, err := fs.Glob(under, "*/*/plugin.wasm")
	if err != nil {
		t.Fatal(err)
	}
	modules := make(map[string][]byte, len(names))
	for _, name := range names {
		if modules[name], err = fs.ReadFile(under, name); err != nil {
			t.Fatal(err)
		}
	}
	return modules
}

// opensUnderTheLimits fails t where the host refuses wasm before a call, on
// the compiler it picks, and where it would not have the compiler.
func opensUnderTheLimits(t *testing.T, wasm []byte) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt, err := started(ctx, compilerConfig)
	if err != nil {
		t.Fatalf("the host would run the interpreter here: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if got := engineOf(rt); got != wazevoPkg {
		t.Fatalf("the runtime runs on %s; want %s", got, wazevoPkg)
	}
	wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
	_, least, err := compile(ctx, rt, wasi, wasm, shippedCompile(t))
	if err != nil {
		t.Fatalf("the host refuses it: %v", err)
	}
	if int64(least) > MemoryLimit {
		t.Errorf("it starts with %d bytes of memory, past the %d a call may", least, MemoryLimit)
	}
}
