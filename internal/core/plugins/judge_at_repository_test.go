package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// takesAtRepository is the good manifest of a plugin whose tool takes its
// config from the repository's root too.
func takesAtRepository() plugin.Tool {
	yes := true
	m := good()
	m.Needs = []string{plugin.FeatureConfigAtRepository}
	m.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}, AtRepository: &yes}
	return m
}

// TestJudgeHoldsAtRepositoryToItsFeature: config.at_repository and the feature
// config-at-repository are each held with the other, and only true is a value.
// Risk: an engine from before the member takes a plugin and drops what it says.
func TestJudgeHoldsAtRepositoryToItsFeature(t *testing.T) {
	t.Parallel()
	m := takesAtRepository()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse at_repository: %v", err)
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
			"/config/at_repository", "needs does not name config-at-repository",
		},
		"the feature without a config": {
			func(m *plugin.Tool) { m.Config = nil },
			"/needs/0", "no config.at_repository",
		},
		"false": {
			func(m *plugin.Tool) { no := false; m.Config.AtRepository = &no },
			"/config/at_repository", "only true",
		},
	} {
		m := takesAtRepository()
		row.plant(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
