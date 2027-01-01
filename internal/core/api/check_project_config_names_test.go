package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// eslintNames are the config names of eslint's row of the shipped readers
// table, in its order.
func eslintNames() []string {
	return []string{"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", "eslint.config.ts", "eslint.config.mts", "eslint.config.cts"}
}

// readsProjectOrNot are the two manifests an entries row gives way to: one that
// says its plugin reads other files of the project, and one that does not.
func readsProjectOrNot() map[string]*bool {
	return map[string]*bool{"reads the project": new(true), "reads the config alone": nil}
}

// TestAnEntriesRowGivesWayToAPluginThatNamesTheSameConfig: with the rule off in
// the project's config, check finds it, whether or not the manifest says its
// plugin reads other files of the project.
//
// Risk: a plugin that reads more than the config meets its tool's row, and no
// rule of the tool is checked.
// Planted: the row stays beside a manifest with config.project.
func TestAnEntriesRowGivesWayToAPluginThatNamesTheSameConfig(t *testing.T) {
	t.Parallel()
	for name, reads := range readsProjectOrNot() {
		got, p := toolProject(t, "eslint", eslintNames(), true, func(p *porttest.StandinPlugin) {
			p.Facts.Config.Project = reads
			// off in the project's config, on in the release's own file
			p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				on := !slices.ContainsFunc(req.Config, func(f plugin.Config) bool { return f.Path == "eslint.config.js" })
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "errcheck", On: on}}}, nil
			}
		})
		if !slices.Contains(p.Calls(), plugin.OpEntries) || !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Rule == "base.errors.1" }) || strings.Contains(placeRows(got), "eslint rules were not checked") {
			t.Errorf("%s: calls %v, findings %+v; want the rule found off\n%s", name, p.Calls(), got.Findings, placeRows(got))
		}
	}
}

// TestAnEntriesRowClashesWithAPluginThatNamesOtherConfigs: a manifest with
// other names, fewer or in another order is not the row's config, and neither
// of the two is taken for the tool.
//
// Risk: a file the plugin does not name goes unread in silence.
// Planted: the row gives way whatever the manifest names.
func TestAnEntriesRowClashesWithAPluginThatNamesOtherConfigs(t *testing.T) {
	t.Parallel()
	swapped := eslintNames()
	swapped[0], swapped[1] = swapped[1], swapped[0]
	for name, names := range map[string][]string{"other": {"eslint.config.json"}, "fewer": eslintNames()[:1], "swapped": swapped} {
		for manifest, reads := range readsProjectOrNot() {
			got, p := toolProject(t, "eslint", names, true, func(p *porttest.StandinPlugin) { p.Facts.Config.Project = reads })
			if !strings.Contains(placeRows(got), "one of the two has to go") || slices.Contains(p.Calls(), plugin.OpEntries) {
				t.Errorf("%s names, %s: calls %v, want the two to clash\n%s", name, manifest, p.Calls(), placeRows(got))
			}
		}
	}
}
