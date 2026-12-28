package plugin

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/birdtable/gragas/internal/tally"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// compilerConfig is RuntimeConfig with wazero's compiler in place of the
// interpreter: the same features, memory pages and end with a call's context.
// It is the one call that picks the compiler (arch.ports.6).
func compilerConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfigCompiler().
		WithCoreFeatures(api.CoreFeaturesV2 &^ api.CoreFeatureReferenceTypes).
		WithMemoryLimitPages(wasm32Pages).
		WithCloseOnContextDone(true)
}

// started is a runtime made from config, with WASI preview 1 instantiated in
// it. A panic of wazero's in either is answered as an error: its compiler asks
// for executable memory as soon as a runtime is made, before any plugin's
// bytes are read, and panics where the system refuses it. Whatever the panic
// is, the host then does without the compiler, so its kind is not read.
func started(ctx context.Context, config func() wazero.RuntimeConfig) (rt wazero.Runtime, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the runtime could not be made: %v", p)
		}
		if err != nil && rt != nil {
			rt, err = nil, errors.Join(err, rt.Close(ctx))
		}
	}()
	rt = wazero.NewRuntimeWithConfig(ctx, config())
	return rt, instantiateWASI(ctx, rt)
}

// probe is the smallest module that has code to compile: one function that
// takes, answers and does nothing.
const probe = "\x00asm\x01\x00\x00\x00" +
	"\x01\x04\x01\x60\x00\x00" + // one type, () -> ()
	"\x03\x02\x01\x00" + // one function of it
	"\x0a\x04\x01\x02\x00\x0b" // its body: no locals, end

// recovered is rt's CompileModule, with a panic on the calling goroutine
// answered as an error. A panic in a compile worker cannot be recovered, and
// ends the program.
func recovered(ctx context.Context, rt wazero.Runtime, wasm []byte) (cm wazero.CompiledModule, err error) {
	defer func() {
		if p := recover(); p != nil {
			cm, err = nil, fmt.Errorf("the compiler panicked: %v", p)
		}
	}()
	defer tally.Start("compile", fmt.Sprintf("bytes=%d module=%x", len(wasm), sha256.Sum256(wasm)))()
	cm, err = rt.CompileModule(ctx, wasm)
	return cm, errors.Join(err) // the same words, for compileWithin to say
}

// compiles is whether rt still compiles probe, asked after a module did not
// compile: a system that refuses the compiler its memory at the end of a
// compile refuses probe too, and that is no fault of the module's.
func compiles(ctx context.Context, rt wazero.Runtime) bool {
	cm, err := recovered(ctx, rt, []byte(probe))
	return err == nil && cm.Close(ctx) == nil
}
