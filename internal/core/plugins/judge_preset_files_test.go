package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestJudgeHoldsPresetMoreToTheFeature: preset.more with no preset-files in
// needs is refused at /preset/more, and preset-files with no more at /needs/0.
// Risk: a manifest that names further files without the feature is opened, and
// the engine writes the first and drops the rest without a word.
func TestJudgeHoldsPresetMoreToTheFeature(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		needs      []string
		more       []plugin.PresetExtra
		path, says string
	}{
		"more with no preset-files in needs": {
			[]string{}, []plugin.PresetExtra{{}}, "/preset/more", "needs does not name preset-files",
		},
		"preset-files in needs with no more": {
			[]string{plugin.FeaturePresetFiles}, nil, "/needs/0", "holds no preset.more",
		},
	} {
		m := counting()
		m.Baseline, m.Needs = nil, row.needs
		if m.Preset == nil {
			m.Preset = &plugin.ManifestPreset{Path: "tool.json"}
		}
		m.Preset.More = row.more
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
