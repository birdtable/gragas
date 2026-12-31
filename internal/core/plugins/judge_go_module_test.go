package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// needsAModule is the good manifest of a plugin whose tool needs a Go module.
func needsAModule() plugin.Tool {
	yes := true
	m := good()
	m.Needs = []string{plugin.FeatureGoModule}
	m.Wiring = &plugin.Wiring{GoModule: &yes}
	return m
}

// TestJudgeHoldsGoModuleToItsFeature: wiring.go_module and the feature
// go-module are each held with the other, and only true is a value.
// Risk: an engine from before the member takes a plugin and drops what it says,
// or a manifest says false, which reads as a question nobody asked.
func TestJudgeHoldsGoModuleToItsFeature(t *testing.T) {
	t.Parallel()
	m := needsAModule()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse go_module: %v", err)
	}
	if err := plugins.Judge(m); err != nil {
		t.Fatalf("Judge = %v, want nil", err)
	}
	for name, row := range map[string]struct {
		plant      func(m *plugin.Tool)
		path, says string
	}{
		"the member without the feature": {
			func(m *plugin.Tool) { m.Needs = []string{} },
			"/wiring/go_module", "needs does not name go-module",
		},
		"the feature without wiring": {
			func(m *plugin.Tool) { m.Wiring = nil },
			"/needs/0", "no wiring.go_module",
		},
		"the feature without the member": {
			func(m *plugin.Tool) { m.Wiring = &plugin.Wiring{InstallRaises: []plugin.InstallRaise{"go"}} },
			"/needs/0", "no wiring.go_module",
		},
		"false": {
			func(m *plugin.Tool) { no := false; m.Wiring.GoModule = &no },
			"/wiring/go_module", "only true",
		},
	} {
		m := needsAModule()
		row.plant(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
