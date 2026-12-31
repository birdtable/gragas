package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestANoConfigRowGivesWayToThePluginThatReadsItsPlacedFile: go takes no config
// file of its own, and a plugin may place one it is run with. Where the pinned
// release holds a plugin that reads that file, the plugin judges go, and the run
// is not ready where it is not installed. Until then go's rules are named as not
// checked, and so they are where the held plugin reads no entries.
//
// Risk: a project with no such file reads as clean, or go's rules are judged by
// nobody once its plugin ships.
// Planted: the row stays beside the plugin, or goes with no plugin held.
func TestANoConfigRowGivesWayToThePluginThatReadsItsPlacedFile(t *testing.T) {
	t.Parallel()
	const tool, file, mod = "go", "go-analyzers.json", "\x00asm\x01\x00\x00\x00"
	const folder, placed, set = "plugins/" + tool + "/1.0.0/", ".gragas/presets/" + tool + "/" + file, `{"on":["errcheck"]}` + "\n"
	const byRow = "it takes no config file, so there is nothing to compare them with"
	for name, c := range map[string]struct {
		provides        string // what the held plugin provides, "" for none held
		placed          string // the project's own copy, "" for none
		installed       bool
		row, asks, left bool
		weaker          bool // go's rule is a finding
	}{
		"none held":               {left: true},
		"held, and reads entries": {provides: `"entries"`, placed: set, installed: true, asks: true},
		"held, and weaker here":   {provides: `"entries"`, placed: "{}\n", installed: true, asks: true, weaker: true},
		"held, and no file here":  {provides: `"entries"`, installed: true, asks: true, weaker: true},
		"held, and not installed": {provides: `"entries"`, placed: set},
		"held, with no entries":   {provides: `"findings"`, placed: set, installed: true, row: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			shape := releaseShape{bound: tool}
			files := map[string]string{"go.mod": "module x\n"}
			if c.placed != "" {
				files[placed] = c.placed
			}
			if c.provides != "" {
				shape.beside = map[string]string{
					folder + "plugin.wasm": mod,
					folder + "plugin.json": `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool +
						`", "tool_versions": ">=1.0.0 <3.0.0", "targets": ["source", "config"], "provides": [` + c.provides + `], "delivery": "place", "extends": false, "place": ["` + file + `"], ` +
						`"setting": {"file": "` + file + `", "argv": ["--config", "{file}"]}, "warning": false, ` +
						`"programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <3.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n",
					"presets/" + tool + "/" + file: set,
				}
			}
			w, l, a := linterPinned(t, "go", files, false, shape)
			l.Root = w.Seed("/proj", files)
			a.Plugins.Root = l.Root
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: files}}})
			w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.5.0"})
			w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
			var p *porttest.StandinPlugin
			if c.installed {
				p = servedBy(w.World, l.Root, tool, "1.0.0", tool)
				p.Facts.ToolVersions = ">=1.0.0 <3.0.0"
				p.Facts.Targets = []plugin.Target{plugin.TargetSource, plugin.TargetConfig}
				p.Facts.Config, p.Facts.Build = nil, &plugin.ManifestBuild{Names: []string{file}, Inputs: []string{}}
				p.Facts.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: file, Argv: []string{"--config", "{file}"}}}
				p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
				if !c.asks {
					p.Facts.Provides = slices.DeleteFunc(slices.Clone(p.Facts.Provides), func(o plugin.Op) bool { return o == plugin.OpEntries })
				}
				p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
					return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: file, Role: plugin.RoleBuilt, Text: set}}}, nil
				}
				p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					on := len(req.Config) == 1 && *req.Config[0].Data.Text == set
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "errcheck", On: on}}}, nil
				}
			}
			ports := w.Ports()
			var b porttest.Bundles
			b.Put(string(l.Root), model.PluginRef{Name: tool, Version: "1.0.0"}, listManifest(tool, "1.0.0"), listWasm())
			ports.Bundles = readsOnly{&b}
			got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
			if err != nil {
				t.Fatal(err)
			}
			rows := placeRows(got)
			if strings.Contains(rows, byRow) != c.row || strings.Contains(rows, "one of the two has to go") {
				t.Errorf("the row of go stands %v, want %v:\n%s", !c.row, c.row, rows)
			}
			if asked := p != nil && slices.Contains(p.Calls(), plugin.OpEntries); asked != c.asks {
				t.Errorf("the plugin was asked for its entries: %v, want %v\n%s", asked, c.asks, rows)
			}
			open := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == tool && n.Bindings > 0 && n.Left == nil })
			if want := !c.asks && !c.left; open != want || want && got.Word() != model.NotReady {
				t.Errorf("go is open %v, want %v, and the run ends %s:\n%s", open, want, got.Word(), rows)
			}
			weaker := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return f.Kind == model.GateToolConfig && f.Rule == "base.errors.1" && f.Fails()
			})
			if weaker != c.weaker {
				t.Errorf("go's rule fails the check: %v, want %v: %+v", weaker, c.weaker, got.Findings)
			}
			left := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return n.Tool == tool && n.Left != nil && slices.Contains(n.Left.Rules, "base.errors.1")
			})
			if left != c.left {
				t.Errorf("go's rule is named as not checked by anything held: %v, want %v:\n%s", left, c.left, rows)
			}
		})
	}
}
