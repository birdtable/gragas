package plugintest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// planning is a module that answers one operation, plan, and does nothing
// else. It is called by Raw alone: any other call is a nil call, and panics.
type planning struct{ plugintest.Caller }

func (planning) Raw(_ context.Context, request []byte) ([]byte, error) {
	if strings.Contains(string(request), `"op":"plan"`) {
		return []byte("{}"), nil
	}
	return nil, nil
}

// TestAModuleThatAnswersOneOperationIsNoHarness: C26 sends a request of every
// operation, so a module that answers one of them alone is red, and one that
// was not opened is not run, which is never done. Risk: a tool's plugin whose
// manifest says harness passes by answering only what is not asked.
func TestAModuleThatAnswersOneOperationIsNoHarness(t *testing.T) {
	t.Parallel()
	e := plugintest.Engine{Contract: 4, Features: []string{}, Harness: func(plugin.Harness) error { return nil }, Encode: func(r plugin.Request) ([]byte, error) { return canon.Encode(r.ToCanon(), canon.Canonical) }}
	last := func(b plugintest.Bundle) (model.PluginCheck, model.Word) {
		checks := plugintest.RunHarness(t.Context(), e, b)
		return checks[len(checks)-1], model.PluginTest{Kind: model.PluginTestHarness, Checks: checks}.Word()
	}
	got, word := last(plugintest.Bundle{Wasm: wasm(), HasWasm: true, Plugin: planning{}})
	if got.N != model.PluginIdleCheck || got.Status != model.CheckFailed || len(got.What) != 1 || !strings.HasPrefix(got.What[0], "plan printed 2 bytes") || word != model.Findings {
		t.Errorf("C26 of a module that answers plan = %+v, word %v; want it failed, naming plan alone", got, word)
	}
	got, _ = last(plugintest.Bundle{Wasm: wasm(), HasWasm: true})
	if got.Status != model.CheckNotRun {
		t.Errorf("C26 with no module opened = %+v; want not run", got)
	}
}
