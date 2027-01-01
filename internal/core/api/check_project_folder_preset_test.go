package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFolderProjectsReleasePresetFindsItsPackages: a project in a folder, its
// plugins asked there, whose tool loads from resolve_from: the release's preset
// is read with the packages of the project's folder, and where there are none
// the row names that folder. The preset built with a value of the pin's change
// is read in the same place.
// Planted: the preset read as if it lay at the repository's top (both red); the
// one with the changed value read there (the third red).
// Risk: check never ends 0 in a folder that has its packages installed.
func TestAFolderProjectsReleasePresetFindsItsPackages(t *testing.T) {
	t.Parallel()
	const folder, config = "svc", "standin.yml"
	doc := twoStandinRules(t)
	const line = `{"rule": "go.errors.2", "value": false, "reason": "ours"}`
	for name, c := range map[string]struct {
		installed bool
		changes   string
	}{"installed in the folder": {installed: true}, "installed nowhere": {}, "with a line of change": {true, line}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			installed := c.installed
			files := map[string]string{config: "a off\n", "x.go": "package p\n"}
			if installed {
				files["node_modules/a/i.js"] = ""
			}
			got, _, err := (placedProject{
				held: presetKeys, folder: folder, files: files, changes: c.changes,
				manifest: []string{
					`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"]}, "wiring": {"run_line": "standin run"}, `,
					`"needs": []`, `"needs": ["entry-except"]`,
				},
				bundle: func(string) string { return bookText(t, doc) },
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
					w.SeedRepo(root, porttest.Repo{Bases: noBases(), Index: map[string]string{path.Join(folder, config): "a off\n"}})
					p := excepting(w, w.Seed(path.Join(string(root), folder), nil))
					p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
					p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
					return p
				},
				wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
					readsScratch(ports, a)
					a.Plugins.Root = opened(t, ports.Tree, path.Join(string(a.Plugins.Root), folder))
					sandbox := &scriptedSandbox{level: model.Sandboxed}
					if installed {
						a.Plugins.Sandbox = linkedWhere{sandbox, "/" + folder + "/node_modules"}
					} else {
						a.Plugins.Sandbox = unlinked{sandbox}
					}
					a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
				},
			}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			rows := rowSaying(got, "packages not installed")
			if installed {
				// the project turned "a" off: only a read preset can say so
				judged := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.Rule == "go.errors.1" })
				if len(rows) != 0 || !judged {
					t.Errorf("go.errors.1 was not judged: %+v with the rows %+v", got.Findings, got.NotChecked)
				}
				return
			}
			if len(rows) == 0 {
				t.Fatalf("no row of packages not installed: %+v", got.NotChecked)
			}
			for _, r := range rows {
				if !strings.Contains(r.Msg, `"svc/node_modules"`) {
					t.Errorf("the row does not name svc/node_modules: %q", r.Msg)
				}
			}
		})
	}
}
