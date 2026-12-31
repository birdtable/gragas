package plugin

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestACompiledTrialRunsUnderTheCompilerWithTheLimitsOfACall: TryCompiled's
// trial runs on the compiler on a host that runs the interpreter, answers as
// it does, ends over the same memory and time limits, and runs nothing once
// closed. Risk: plugin test calls the interpreter twice and says both passed.
func TestACompiledTrialRunsUnderTheCompilerWithTheLimitsOfACall(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name   string
		module mod
		check  func(out []byte, err error) bool
	}{
		{"planted: the echo answers the request", echo(), func(out []byte, err error) bool { return err == nil && bytes.Equal(out, []byte("request")) }},
		{"a grow past the memory limit", growingOnce(), func(_ []byte, err error) bool { return limitOf(err) == plugin.LimitMemory }},
		{"a call past the time limit", spinning(), func(_ []byte, err error) bool { return limitOf(err) == plugin.LimitTime }},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			module := row.module.bytes()
			r := newRigWithin(t, manifestOf(t, module), module, []string{}, time.Second)
			tr, err := r.host.TryCompiled(t.Context(), plugin.Tool{}, module)
			if err != nil {
				t.Fatalf("TryCompiled = %v; want the module tried", err)
			}
			t.Cleanup(func() { _ = tr.Close() })
			compiled, is := tr.(*compiledTrial)
			if !is || engineOf(compiled.host.rt) != wazevoPkg {
				t.Fatalf("the trial is %T, which does not run on the compiler", tr)
			}
			out, err := tr.Raw(t.Context(), []byte("request"))
			if !row.check(out, err) {
				t.Errorf("Raw = %q, %v", out, err)
			}
			if err := tr.Close(); err != nil {
				t.Fatal(err)
			}
			if out, err := tr.Raw(t.Context(), []byte("request")); err == nil || out != nil {
				t.Errorf("Raw on a closed trial = %q, %v; want it refused", out, err)
			}
		})
	}
}

// TestACompiledTrialWhereNothingCompilesIsNoRefusalOfTheModule: a system that
// refuses the compiler answers port.ErrNoCompiler with the cause, and no
// interpreter's trial in its place; a module the compiler refuses is
// port.ErrModule.
func TestACompiledTrialWhereNothingCompilesIsNoRefusalOfTheModule(t *testing.T) {
	t.Parallel()
	module := echo().bytes()
	r := newRig(t, manifestOf(t, module), module)
	r.host.compiler = refusedMemory
	var said []error
	r.host.cfg.Interpreting = func(cause error) { said = append(said, cause) }
	tr, err := r.host.TryCompiled(context.WithoutCancel(t.Context()), plugin.Tool{}, module)
	if tr != nil || !errors.Is(err, port.ErrNoCompiler) || errors.Is(err, port.ErrModule) || !strings.Contains(err.Error(), "mmap: operation not permitted") {
		t.Errorf("TryCompiled = %v, %v; want %v with its cause", tr, err, port.ErrNoCompiler)
	}
	if len(said) != 0 {
		t.Errorf("the host said %v; want the refusal answered and nothing said", said)
	}
	r = newRig(t, manifestOf(t, module), module)
	tr, err = r.host.TryCompiled(t.Context(), plugin.Tool{}, []byte("no module"))
	if tr != nil || !errors.Is(err, port.ErrModule) || errors.Is(err, port.ErrNoCompiler) {
		t.Errorf("TryCompiled of no module = %v, %v; want %v", tr, err, port.ErrModule)
	}
}
