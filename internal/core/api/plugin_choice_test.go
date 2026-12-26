package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTwoPluginsThatBothServeTheTestedVersionEndEveryPathInTheSameWords: where a-lint and b-lint both serve the tested 2.5.0, the rank, the
// listing, the preset and the audit entries each refuse, naming both, and no
// plugin is asked. The plant is a path that picks one of the two.
func TestTwoPluginsThatBothServeTheTestedVersionEndEveryPathInTheSameWords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const want = "the plugins a-lint 1.0.0 and b-lint 1.0.0 both serve lint-a 2.5.0"
	both := func(w *porttest.World, root model.Root) {
		for _, name := range []string{"a-lint", "b-lint"} {
			p := servedBy(w, root, name, "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Extends = true
			p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
		}
	}
	tested := &model.Tested{Tools: []model.Version{{Name: "lint-a", Version: "2.5.0"}}}

	w, root := listWorld(t, valueBook())
	both(w, root)
	_, rankErr := coreapi.ListConflicts(ctx, w.Ports(), root)

	w, root = listWorld(t, boundBook("    - {name: lint-a, version: 2.5.0}\n"))
	both(w, root)
	_, listErr := coreapi.ListTools(ctx, w.Ports(), root)

	w, root = presetWorldNoPlugin(t, presetRulesActive(), map[string]string{
		"book/rulebook.yaml":                 bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n  min_engine: 0.1.0\n",
		"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	})
	both(w, root)
	_, _, presetErr := coreapi.Preset(ctx, w.Ports(), changeAsk(root, "gragas preset"))

	call, _, _ := coreapi.PluginAuditEntries(coreapi.AuditPlugins{Plugins: w.Ports().Plugins, Root: root}, tested)("lint-a")
	_, auditErr := call(ctx, plugin.PlanRequest{})

	for name, err := range map[string]error{"rank": rankErr, "listing": listErr, "preset": presetErr} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v; want the words %q", name, err, want)
		}
	}
	if auditErr == nil || !strings.Contains(auditErr.Error(), want) {
		t.Errorf("audit: %v; want the words %q", auditErr, want)
	}
}
