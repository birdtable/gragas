package plugin

import (
	"context"
	"io/fs"
	"os"
	"path"
	"runtime/debug"
	"slices"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// shippedLimit is the time of one compile and of one call here: the rows
// compare answers, the interpreter's slowest call is many times the compiler's,
// and under the race detector a compile outruns TimeLimit.
const shippedLimit = 5 * time.Minute

// shippedCompile is the time a row gives a compile: the product's TimeLimit,
// which TestNoLimitRefusesAShippedPlugin is the proof of, and shippedLimit
// under the race detector, which makes the compiler many times slower, so no
// row that uses it holds a compile to TimeLimit there. It reads the detector
// from the program's own build settings, and fails t where they cannot be read.
func shippedCompile(t *testing.T) time.Duration {
	t.Helper()
	info, ok := debug.ReadBuildInfo()
	if !ok || !slices.ContainsFunc(info.Settings, func(s debug.BuildSetting) bool { return s.Key == "-compiler" }) {
		t.Fatal("the test program has no build settings, so nothing says whether the race detector is on")
	}
	if slices.Contains(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"}) {
		return shippedLimit
	}
	return TimeLimit
}

// TestTheShippedPluginsAnswerAlikeInBothModes: every module under plugins,
// given the request of each of its cases, writes the same bytes under the
// interpreter and under the compiler.
func TestTheShippedPluginsAnswerAlikeInBothModes(t *testing.T) {
	t.Parallel()
	plugins := os.DirFS("../../../plugins")
	bundles, err := fs.Glob(plugins, "*/*")
	if err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, bundle := range bundles {
		wasm, err := fs.ReadFile(plugins, path.Join(bundle, "plugin.wasm"))
		if err != nil {
			continue
		}
		ran++
		t.Run(bundle, func(t *testing.T) {
			t.Parallel()
			answersAlike(t, plugins, bundle, wasm)
		})
	}
	if ran == 0 {
		t.Fatal("no module under plugins; want the shipped ones")
	}
}

// TestTheReleasedPluginsAnswerAlikeInBothModes: the same for every released
// module plugin-limits writes under .gragas/limit-modules, with the cases it
// writes beside it. A tree without that folder has none.
func TestTheReleasedPluginsAnswerAlikeInBothModes(t *testing.T) {
	t.Parallel()
	const dir = "../../../.gragas/limit-modules"
	for name, wasm := range shippedIn(t, dir) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			answersAlike(t, os.DirFS(dir), path.Dir(name), wasm)
		})
	}
}

// answersAlike fails t unless wasm, given the request of each case of bundle in
// under, writes the same bytes in both engines.
func answersAlike(t *testing.T, under fs.FS, bundle string, wasm []byte) {
	t.Helper()
	requests, err := fs.Glob(under, path.Join(bundle, "testdata/cases/*/request.json"))
	if err != nil || len(requests) == 0 {
		t.Fatalf("%s holds no case's request: %v", bundle, err)
	}
	var both []func(stdin []byte) ([]byte, error)
	for _, mode := range modes() {
		both = append(both, answering(t, mode, wasm))
	}
	for _, name := range requests {
		stdin, err := fs.ReadFile(under, name)
		if err != nil {
			t.Fatal(err)
		}
		interpreted, ierr := both[0](stdin)
		compiled, cerr := both[1](stdin)
		if ierr != nil || cerr != nil {
			t.Errorf("%s: the interpreter ends %v, the compiler %v; want both to answer", name, ierr, cerr)
			continue
		}
		if len(interpreted) == 0 || string(interpreted) != string(compiled) {
			t.Errorf("%s: the interpreter writes %.300q, the compiler %.300q; want one answer", name, interpreted, compiled)
		}
	}
}

// answering is wasm compiled once in a runtime of mode, as Open does, and what
// makes one call of it.
func answering(t *testing.T, m mode, wasm []byte) func(stdin []byte) ([]byte, error) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt := wazero.NewRuntimeWithConfig(ctx, m.config())
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if got := engineOf(rt); got != m.engine {
		t.Fatalf("the runtime runs on %s; want %s", got, m.engine)
	}
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		t.Fatal(err)
	}
	cm, least, err := compile(ctx, rt, rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions(), wasm, shippedLimit)
	if err != nil {
		t.Fatalf("%s: %v", m.name, err)
	}
	return func(stdin []byte) ([]byte, error) {
		return run(ctx, callsWithin(shippedLimit), rt, cm, least, input{stdin: stdin, say: func(log string) string { return log }})
	}
}
