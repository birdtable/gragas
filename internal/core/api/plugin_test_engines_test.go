package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPluginTestRunsEachCaseUnderTheCompilerToo: a module the compiler refuses,
// or that answers a case otherwise under it, fails plugin test with the engine
// and the case named; where nothing can be compiled the test says that half
// was not run, and is not done. Risk: a plugin that passes plugin test and
// fails a project's check, which compiles it.
func TestPluginTestRunsEachCaseUnderTheCompilerToo(t *testing.T) {
	t.Parallel()
	files := pluginBundle()
	onPlan := func(answer []byte, err error) func(rawCall, []byte) ([]byte, error) {
		return func(a rawCall, saved []byte) ([]byte, error) {
			if a.name != "2-plan" {
				return saved, nil
			}
			return answer, err
		}
	}
	for _, c := range []struct {
		name    string
		answer  func(rawCall, []byte) ([]byte, error)
		refused error
		// check is the one check that is not passed, with its status and
		// what it says
		check        int
		status, said string
		word         model.Word
	}{
		{name: "the two answer alike", word: model.Done},
		{name: "another answer under the compiler", answer: onPlan([]byte(`{"ok":{"final":true,"steps":[]}}`), nil),
			check: 11, status: model.CheckFailed, said: "case 2-plan: under the compiler it answered other bytes than under the interpreter", word: model.Findings},
		{name: "a call that ends only under the interpreter", answer: onPlan(nil, errors.New("wasm error: unreachable")),
			check: 7, status: model.CheckFailed, said: "case 2-plan: under the compiler the call did not end with exit code 0 within the limits: wasm error: unreachable", word: model.Findings},
		{name: "a module the compiler refuses", refused: fmt.Errorf("%w: it does not compile: too large", port.ErrModule),
			check: 5, status: model.CheckFailed, said: "the compiler refuses the module: the plugin's module is refused: it does not compile: too large", word: model.Findings},
		{name: "a system that lets nothing be compiled", refused: fmt.Errorf("%w: mmap: operation not permitted", port.ErrNoCompiler),
			check: 5, status: model.CheckNotRun, said: "the compiler's half was not run, since the system lets nothing be compiled: mmap: operation not permitted", word: model.NotReady},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Seed("plugins/lint-a/2.0.0", files)
			w.PluginsOf().Trial = pluginModule(t, files, nil)
			w.PluginsOf().CompiledErr = c.refused
			if c.answer != nil {
				w.PluginsOf().Compiled = pluginModule(t, files, c.answer)
			}
			got, err := coreapi.PluginTest(context.Background(), w.Ports(), "plugins/lint-a/2.0.0", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.Word() != c.word {
				t.Errorf("the run is %s, want %s: %+v", got.Word(), c.word, got.Checks)
			}
			for _, check := range got.Checks {
				switch {
				case check.N == c.check:
					if check.Status != c.status || !slices.ContainsFunc(check.What, func(s string) bool { return strings.Contains(s, c.said) }) {
						t.Errorf("C%d is %s %q, want %s saying %q", check.N, check.Status, check.What, c.status, c.said)
					}
				case check.Status == model.CheckFailed || check.Status == model.CheckNotRun:
					t.Errorf("C%d is %s %q, want it passed or not asked", check.N, check.Status, check.What)
				}
				// Where the compiler ran nothing, C11 says what it did not
				// compare and never that both engines passed.
				if c.refused != nil && check.N == 11 {
					if !slices.ContainsFunc(check.What, func(s string) bool { return strings.Contains(s, "did not compare the compiler's answers") }) {
						t.Errorf("C11 is %s %q, want it to say it did not compare the compiler's answers", check.Status, check.What)
					}
				}
			}
		})
	}
}
