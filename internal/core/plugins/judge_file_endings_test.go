package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// saysItsEndings is the good manifest of a plugin that says which files its
// tool reads.
func saysItsEndings() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeatureFileEndings}
	m.FileEndings = &plugin.FileEndings{ByDefault: []string{".ts"}, WhereNamed: []string{".astro"}}
	return m
}

// TestJudgeHoldsFileEndingsToItsFeature: file_endings and the feature
// file-endings are each held with the other. Risk: an engine from before the
// member takes a plugin and drops what it says.
func TestJudgeHoldsFileEndingsToItsFeature(t *testing.T) {
	t.Parallel()
	m := saysItsEndings()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse file_endings: %v", err)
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
			"/file_endings", "needs does not name file-endings",
		},
		"the feature without the member": {
			func(m *plugin.Tool) { m.FileEndings = nil },
			"/needs/0", "no file_endings",
		},
	} {
		m := saysItsEndings()
		row.plant(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
