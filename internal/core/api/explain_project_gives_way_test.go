package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestExplainReadsTheConfigOfThePluginARowGivesWayTo: where the pinned release
// holds the plugin of a tool with a yaml-keys row, explain reads the config the
// plugin's manifest names, as check does, and the row's where it holds none. So
// it is with a no-config row, which has the plugin asked with no file, and
// with eslint's entries row, which gives way to a plugin that names the config,
// held or not, and names the file in a project with no plugin.
// Planted: explain takes the row's files, or none, whatever the release holds,
// or eslint's row counts only.
// Risk: explain answers for a file check does not judge.
func TestExplainReadsTheConfigOfThePluginARowGivesWayTo(t *testing.T) {
	t.Parallel()
	const rule, key, own = "go.errors.1", "changesDir", "own.yml"
	const mod = "\x00asm\x01\x00\x00\x00"
	for name, c := range map[string]struct {
		tool, rows string
		held, bare bool
	}{
		"held by the release": {keyedTool, ".changie.yaml", true, false}, "not held": {keyedTool, ".changie.yaml", false, false},
		"no config, held": {"go", ".changie.yaml", true, false}, "no config, not held": {"go", ".changie.yaml", false, false},
		"entries, held": {"eslint", "eslint.config.js", true, false}, "entries, not held": {"eslint", "eslint.config.js", false, false},
		"entries, no plugin":         {"eslint", "eslint.config.js", false, true},
		"entries, reads the project": {"eslint", "eslint.config.js", false, false},
	} {
		tool, rows, held, folder := c.tool, c.rows, c.held, "plugins/"+c.tool+"/1.0.0/"
		doc := releasedBook(t)
		for i := range doc.Rules {
			if doc.Rules[i].Origin == model.Imported {
				doc.Rules[i].Origin = model.Authored
			}
			bound := doc.Rules[i].Bindings
			doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
			if doc.Rules[i].ID == rule {
				b := bound[0]
				b.Tool, b.Key, b.Rung, b.Value, b.Options = tool, key, 0, true, nil
				doc.Rules[i].Bindings = []model.Binding{b}
			}
		}
		// eslint's entries row gives way to its own names alone, so the row's
		// file is the plugin's
		names, project := []string{own}, map[string]string{own: "own\n", rows: "changesDir: .changes\n"}
		if tool == "eslint" {
			names, project = eslintNames(), map[string]string{rows: "own\n"}
		}
		e := explainWorldOf(t, func(release map[string]string) {
			release[format.RulebookFile] = releaseJSON(bookText(t, doc))
			release["presets/"+tool+"/standin.conf"] = "set\n"
			if held {
				release[folder+"plugin.wasm"] = mod
				release[folder+"plugin.json"] = `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool +
					`", "tool_versions": ">=1.0.0 <3.0.0", "targets": ["config"], "provides": ["entries"], "delivery": "none", "extends": false, "warning": false, ` +
					`"config": {"files": ["` + strings.Join(names, `", "`) + `"]}, "programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <3.0.0"}], "wasm": "` +
					digest.Prefixed([]byte(mod)) + "\"}\n"
			}
		}, project)
		p := porttest.NewStandinPlugin()
		p.Facts.Name, p.Facts.Tool, p.Facts.Targets = tool, tool, []plugin.Target{plugin.TargetConfig}
		p.Facts.Config = &plugin.ToolConfig{Files: names, Beside: []string{}}
		if name == "entries, reads the project" {
			p.Facts.Config.Project = new(true)
		}
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
		var read []string
		p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			for _, f := range req.Config {
				read = append(read, f.Path)
			}
			on := len(req.Config) == 1 && *req.Config[0].Data.Text != "changesDir: .changes\n"
			return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: key, On: on, Value: canon.Bool(true)}}}, nil
		}
		e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
		e.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.5.0"})
		e.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
		if !c.bare {
			e.PluginsOf().Install(string(e.root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
		}
		ports := e.Ports()
		e.ask.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
		a := &e.ask.Plugins
		a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
		if _, err := e.explain(t, "", untooled); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.bare {
			all, err := e.tools(t)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			i := slices.IndexFunc(all.Tools, func(r model.ProjectTool) bool { return r.Tool == tool })
			if i < 0 || !slices.Equal(all.Tools[i].Files, []string{rows}) {
				t.Errorf("%s: the tools are %+v, want %s read from %s", name, all.Tools, tool, rows)
			}
			continue
		}
		got, err := e.explain(t, "", tool, key)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want, other, word := rows, own, model.ObservedWeaker
		switch {
		case tool == "eslint":
			want, other, word = rows, own, model.ObservedAsSet
		case held:
			want, other, word = own, rows, model.ObservedAsSet
		}
		if len(got.Observations) != 1 || got.Observations[0].Word != word {
			t.Errorf("%s: observations = %+v, not read = %+v; want one, %q", name, got.Observations, got.NotRead, word)
		}
		if tool == "go" && !held {
			if slices.Contains(read, own) || slices.Contains(read, rows) {
				t.Errorf("%s: the plugin was asked with %q, want no file of the project", name, read)
			}
			continue
		}
		if !slices.Contains(read, want) || slices.Contains(read, other) {
			t.Errorf("%s: the plugin was asked with %q, want %s and not %s", name, read, want, other)
		}
	}
}
