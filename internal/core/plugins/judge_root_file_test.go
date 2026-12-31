package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// rooted is a plugin whose built file may also stand at a project's root.
func rooted() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeatureRootFile}
	m.RootFile = new("lintel.config.mjs")
	m.Config = &plugin.ToolConfig{Files: []string{"lintel.config.mjs"}, Beside: []string{"lintel.toml"}}
	return m
}

// TestJudgeHoldsARootFileToItsFeatureAndItsNames: a root file is one the plugin
// builds and the tool takes by itself, of a plugin that extends nothing, and it
// is held with the feature, so an engine that does not know it refuses.
// Risk: a manifest places at the root a file the tool never reads there, or an
// older engine drops the field and says nothing.
func TestJudgeHoldsARootFileToItsFeatureAndItsNames(t *testing.T) {
	t.Parallel()
	m := rooted()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse it: %v", err)
	}
	if err := plugins.Judge(m); err != nil {
		t.Fatalf("Judge = %v, want nothing against it", err)
	}
	for name, c := range map[string]struct {
		plant     func(m *plugin.Tool)
		path, why string
	}{
		"no feature":       {func(m *plugin.Tool) { m.Needs = []string{} }, "/root_file", "root-file"},
		"no file":          {func(m *plugin.Tool) { m.RootFile = nil }, "/needs/0", "root_file"},
		"not built":        {func(m *plugin.Tool) { m.Build.Names = []string{"other.mjs"} }, "/root_file", "build.names"},
		"not a config":     {func(m *plugin.Tool) { m.Config.Files = []string{"other.mjs"} }, "/root_file", "config.files"},
		"no config at all": {func(m *plugin.Tool) { m.Config = nil }, "/root_file", "config.files"},
		"extends":          {func(m *plugin.Tool) { m.Extends, m.Delivery = true, plugin.DeliveryExtend }, "/root_file", "extends"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := rooted()
			c.plant(&m)
			err := plugins.Judge(m)
			if err == nil || !strings.Contains(err.Error(), c.path) || !strings.Contains(err.Error(), c.why) {
				t.Errorf("Judge = %v, want a refusal at %s holding %q", err, c.path, c.why)
			}
		})
	}
}
