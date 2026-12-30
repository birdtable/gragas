package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// startsNone is the good manifest of a plugin that starts no program: its tool
// is the package its release is installed as.
func startsNone() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeatureNoProgram}
	m.Programs = []plugin.Program{}
	m.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	return m
}

// TestJudgeHoldsAManifestWithNoGrantToItsFeature: a manifest with no grant,
// no-program in needs, resolve_from and an npm locate is one the schema and
// Judge take. Without the feature, with a grant beside it, or without either
// place the installed package is found by, it is refused where the table says.
// A manifest that holds grants and none of its tool is refused at /tool as
// before.
// Risk: an empty programs passes as an oversight, or a plugin is taken whose
// tool_versions would judge nothing.
func TestJudgeHoldsAManifestWithNoGrantToItsFeature(t *testing.T) {
	t.Parallel()
	m := startsNone()
	var back plugin.Tool
	if err := back.FromCanon(m.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse the manifest with no grant: %v", err)
	}
	if !back.NoProgram() || len(back.Programs) != 0 {
		t.Errorf("read back with needs %q and %d grants, want no-program and none", back.Needs, len(back.Programs))
	}
	if err := plugins.Judge(m); err != nil {
		t.Fatalf("Judge = %v, want nil", err)
	}
	for name, row := range map[string]struct {
		plant      func(m *plugin.Tool)
		path, says string
	}{
		"no grant and no feature": {
			func(m *plugin.Tool) { m.Needs = []string{} },
			"/programs", "needs does not name no-program",
		},
		"the feature beside a grant": {
			func(m *plugin.Tool) { m.Programs = good().Programs },
			"/needs/0", "holds a grant",
		},
		"the feature with no resolve_from": {
			func(m *plugin.Tool) { m.ResolveFrom = nil },
			"/needs/0", "resolve_from",
		},
		"the feature with no locate": {
			func(m *plugin.Tool) { m.Locate = nil },
			"/needs/0", "npm locate",
		},
		"grants, and none of the tool": {
			func(m *plugin.Tool) { *m = good(); m.Tool = "other" },
			"/tool", "",
		},
	} {
		m := startsNone()
		row.plant(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}
