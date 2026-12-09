package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// counting is the good manifest with a baseline and the feature tool-baseline
// needed: the shape of a tool that keeps a file -> rule -> {count} file.
func counting() plugin.Manifest {
	m := good()
	m.Needs = []string{plugin.FeatureToolBaseline}
	m.Baseline = &plugin.ToolBaseline{Format: plugin.BaselineFormatJson, Each: []string{"*", "*"}, Count: []string{"count"}}
	return m
}

// TestJudgeHoldsABaselineToTheFeature: a baseline with tool-baseline in needs
// is nothing to Judge, and the schema takes it; a baseline with no
// tool-baseline in needs is refused at /baseline, and tool-baseline in needs
// with no baseline at /needs/0, each naming the feature.
// Risk: a manifest whose baseline an older engine does not read is opened
// there, and that engine judges a tool's baseline file by no rule, or a
// feature is claimed that the manifest never uses.
func TestJudgeHoldsABaselineToTheFeature(t *testing.T) {
	t.Parallel()
	m := counting()
	var back plugin.Manifest
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse the manifest with a baseline: %v", err)
	}
	if err := plugins.Judge(m); err != nil {
		t.Fatalf("Judge = %v, want nil", err)
	}
	for name, row := range map[string]struct {
		plant      func(m *plugin.Manifest)
		path, says string
	}{
		"a baseline with no tool-baseline in needs": {
			func(m *plugin.Manifest) { m.Needs = []string{} },
			"/baseline", "needs does not name tool-baseline",
		},
		"tool-baseline in needs with no baseline": {
			func(m *plugin.Manifest) { m.Baseline = nil },
			"/needs/0", "holds no baseline",
		},
	} {
		m := counting()
		row.plant(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
