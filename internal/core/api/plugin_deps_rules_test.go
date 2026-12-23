package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// Only a manifest that states its config loads no code, and whose config's rules are files of their own, has no
// dependency folder linked: its read runs isolated. Risk: a tool that resolves an extends in the folder reading it
// at the isolated level.
func TestWhenADependencyFolderIsLinked(t *testing.T) {
	t.Parallel()
	rules := &plugin.ToolConfig{Files: []string{"a.json"}, RuleFiles: &plugin.ConfigRules{Dirs: "ruleDirs", As: "rules.yml", Ext: []string{".yml"}}}
	for name, tc := range map[string]struct {
		loads  *bool
		config *plugin.ToolConfig
		linked bool
	}{
		"rules in files, loading stated false": {new(false), rules, false},
		"no rule files":                        {new(false), nil, true},
		"loading left out":                     {nil, rules, true},
		"loading stated true":                  {new(true), rules, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ask, ports, sb := hoistedRecord(t, map[string]string{"pkg/node_modules/p/index.js": ""},
				func(m *plugin.Tool) { m.ConfigLoadsCode, m.Config = tc.loads, tc.config })
			if _, ref, err := coreapi.PluginRecord(t.Context(), ports, ask); err != nil || ref != nil {
				t.Fatalf("PluginRecord: %+v, %v", ref, err)
			}
			got := sb.prepared[0]
			if linked := got.Resolve.Path != ""; linked != tc.linked || (got.Level == model.Sandboxed) != tc.linked {
				t.Errorf("linked %v at %s, want linked %v", linked, got.Level, tc.linked)
			}
		})
	}
}
