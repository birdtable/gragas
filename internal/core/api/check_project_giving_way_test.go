package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// keyedTool has a yaml-keys row in the shipped readers table.
const keyedTool = "changie"

// keyedProject is toolProject of keyedTool.
func keyedProject(t *testing.T, held bool, set func(*porttest.StandinPlugin)) (model.ProjectCheck, *porttest.StandinPlugin) {
	t.Helper()
	return toolProject(t, keyedTool, []string{".changie.yaml", ".changie.yml"}, held, set)
}

// toolProject checks a project with a config of tool, the first of names, and a rule bound to a
// key of it that the tool's row says it does not read. The release holds the tool's plugin where held is
// set, and set changes the plugin the project has installed, nil for none.
func toolProject(t *testing.T, tool string, names []string, held bool, set func(*porttest.StandinPlugin)) (model.ProjectCheck, *porttest.StandinPlugin) {
	t.Helper()
	const mod = "\x00asm\x01\x00\x00\x00"
	folder := "plugins/" + tool + "/1.0.0/"
	shape := releaseShape{bound: tool}
	if held {
		shape.beside = map[string]string{
			folder + "plugin.wasm": mod,
			folder + "plugin.json": `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool +
				`", "tool_versions": ">=1.0.0 <3.0.0", "targets": ["source", "config"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
				`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, "config": {"files": [".changie.yaml", ".changie.yml"]}, ` +
				`"programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <3.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n",
			"presets/" + tool + "/standin.conf": "lines\n",
		}
	}
	files := map[string]string{"go.mod": "module x\n", names[0]: "changesDir: .changes\n"}
	w, l, a := linterPinned(t, "go", files, false, shape)
	// a sandbox starts nothing in a root that is no absolute path
	l.Root = w.Seed("/proj", files)
	a.Plugins.Root = l.Root
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: files}}})
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.5.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	var p *porttest.StandinPlugin
	if set != nil {
		p = servedBy(w.World, l.Root, tool, "1.0.0", tool)
		p.Facts.ToolVersions = ">=1.0.0 <3.0.0"
		p.Facts.Targets = []plugin.Target{plugin.TargetSource, plugin.TargetConfig}
		p.Facts.Config = &plugin.ToolConfig{Files: names, Beside: []string{}}
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
		p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "errcheck", On: true}}}, nil
		}
		set(p)
	}
	ports := w.Ports()
	var b porttest.Bundles
	b.Put(string(l.Root), model.PluginRef{Name: tool, Version: "1.0.0"}, listManifest(tool, "1.0.0"), listWasm())
	ports.Bundles = readsOnly{&b}
	got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got, p
}

// rowOfKeyed is whether the row of keyedTool judged: its reader does not know
// the key of the fixture's rule, and says so.
func rowOfKeyed(got model.ProjectCheck) bool {
	const said = "gragas does not read the key"
	return slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, said) }) ||
		strings.Contains(placeRows(got), said)
}

// TestAYAMLKeysRowJudgesWhereTheReleaseHoldsNoPlugin: with no plugin of the
// tool in the pinned release, its row of the readers table judges.
//
// Risk: the tool is judged by nobody until its plugin ships.
// Planted: every yaml-keys row gives way.
func TestAYAMLKeysRowJudgesWhereTheReleaseHoldsNoPlugin(t *testing.T) {
	t.Parallel()
	if got, _ := keyedProject(t, false, nil); !rowOfKeyed(got) {
		t.Errorf("the row did not judge: %+v\n%s", got.Findings, placeRows(got))
	}
}

// TestAYAMLKeysRowGivesWayToThePluginTheReleaseHolds: the plugin alone judges
// the tool, and neither of the two has to go.
//
// Risk: a tool is judged twice, or by nobody, once its plugin ships.
// Planted: the row stays beside the plugin.
func TestAYAMLKeysRowGivesWayToThePluginTheReleaseHolds(t *testing.T) {
	t.Parallel()
	got, p := keyedProject(t, true, func(*porttest.StandinPlugin) {})
	if rowOfKeyed(got) || strings.Contains(placeRows(got), "one of the two has to go") {
		t.Errorf("the row still counts: %+v\n%s", got.Findings, placeRows(got))
	}
	if !slices.Contains(p.Calls(), plugin.OpEntries) {
		t.Errorf("the plugin was not asked for its entries: %v\n%s", p.Calls(), placeRows(got))
	}
}

// TestAYAMLKeysRowDoesNotJudgeForAPluginThatCannotBeAsked: the release holds
// the tool's plugin, and it is not approved or not installed. The run ends not
// ready, and the row does not judge in the plugin's place.
//
// Risk: a project leaves the plugin unapproved and passes by the weaker row.
// Planted: the row gives way to an opened plugin alone.
func TestAYAMLKeysRowDoesNotJudgeForAPluginThatCannotBeAsked(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(*porttest.StandinPlugin){
		"not approved":  func(p *porttest.StandinPlugin) { p.OpenErr = port.ErrNotApproved },
		"not installed": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _ := keyedProject(t, true, set)
			if rowOfKeyed(got) {
				t.Errorf("the row judged in the plugin's place: %+v\n%s", got.Findings, placeRows(got))
			}
			named := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == keyedTool && n.Bindings > 0 && n.Left == nil })
			if !named || got.Word() != model.NotReady {
				t.Errorf("the run ends %s, want it not ready over %s: %+v\n%s", got.Word(), keyedTool, got.Findings, placeRows(got))
			}
		})
	}
}

// TestAnEntriesRowGivesWayToThePluginThatNamesItsConfig: eslint's row only
// has the plugin asked for its entries, so beside a plugin that names the
// config the plugin alone judges.
//
// Risk: a project with the eslint plugin has none of its ESLint rules judged.
// Planted: the row stays beside the plugin.
func TestAnEntriesRowGivesWayToThePluginThatNamesItsConfig(t *testing.T) {
	t.Parallel()
	got, p := toolProject(t, "eslint", []string{"eslint.config.js"}, true, func(*porttest.StandinPlugin) {})
	if strings.Contains(placeRows(got), "one of the two has to go") {
		t.Errorf("the row still counts:\n%s", placeRows(got))
	}
	if !slices.Contains(p.Calls(), plugin.OpEntries) {
		t.Errorf("the plugin was not asked for its entries: %v\n%s", p.Calls(), placeRows(got))
	}
	if slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == "eslint" && n.Bindings > 0 }) {
		t.Errorf("the rules of eslint were not checked:\n%s", placeRows(got))
	}
}
