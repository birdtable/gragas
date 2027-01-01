package coreapi

import (
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestEachShippedRowStandsBesideAPluginThatNamesItsConfig: for each linter of
// the shipped readers table, a plugin that names the tool's config leaves the
// tool one source, the row's or its own, and never both. The rows of task and
// gragas are no linter's.
//
// Risk: a plugin ships for a tool with a row, and check says one of the two
// has to go and judges neither.
// Planted: a row that neither counts only nor gives way, nor agrees with the
// plugin.
func TestEachShippedRowStandsBesideAPluginThatNamesItsConfig(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/" + ReadersFile)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readerRows(data)
	if err != nil {
		t.Fatal(err)
	}
	// what a manifest that agrees with a row that reads the project names
	projects := map[string][]string{"conftest": {"conftest.toml"}}
	for _, r := range rows {
		if r.Tool == "task" || r.Tool == "gragas" {
			continue
		}
		config := &plugin.ToolConfig{Files: []string{r.Tool + ".config"}}
		// an entries row gives way to its own config names alone
		if r.Kind == audit.KindEntries {
			config.Files = r.Files
		}
		if files, reads := projects[r.Tool]; reads {
			yes := true
			config.Files, config.Project = files, &yes
		}
		held := map[string]plugin.Tool{r.Tool: {Tool: r.Tool, Config: config}}
		by := pluginTools{manifests: map[string]plugin.Tool{r.Tool: held[r.Tool]}}
		sources, both := by.sources(givingWay(sourcesOf(rows), held, nil))
		n := 0
		for _, s := range sources {
			if s.Tool == r.Tool {
				n++
			}
		}
		if n != 1 || len(both) > 0 {
			t.Errorf("the row of %s, of the kind %s: %d sources and both = %v; want one source and none in both", r.Tool, r.Kind, n, both)
		}
	}
}
