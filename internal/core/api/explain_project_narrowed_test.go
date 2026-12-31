package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestExplainAndCheckAskTheOptionsOfTheRulesTheProjectFollows: two rules share
// a key and the project's file holds the options of one; the other's are owed
// only where a package follows it.
//
// Risk: explain calls a file weaker, or check fails it, for options only a rule
// the project does not follow brings, or a rule it does not take.
func TestExplainAndCheckAskTheOptionsOfTheRulesTheProjectFollows(t *testing.T) {
	t.Parallel()
	const tool, key, file = "golangci-lint", "depguard", ".gragas/presets/golangci-lint/golangci.yml"
	const rule, other = "go.errors.1", "go.errors.2"
	names := func(n string) map[string]any { return map[string]any{"rules": map[string]any{n: true}} }
	read := canon.Object{"rules": canon.Object{"a": canon.Bool(true)}}
	for name, c := range map[string]struct {
		followed, scoped bool
		take             string
	}{"the other out of scope": {scoped: true}, "the other not taken": {take: `{"rule":"` + rule + `"}`}, "both followed": {followed: true}} {
		followed := c.followed
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			doc := releasedBook(t)
			doc.Identity.Extends, doc.Exclusions = nil, nil
			at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == rule })
			b := doc.Rules[at].Bindings[0]
			b.Tool, b.Key, b.Rung, b.Value, b.Options = tool, key, 0, true, names("a")
			for i := range doc.Rules {
				doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
				if doc.Rules[i].Origin == model.Imported {
					doc.Rules[i].Origin = model.Authored
				}
			}
			doc.Rules[at].Bindings = []model.Binding{b}
			second := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == other })
			b.Options = names("b")
			doc.Rules[second].Bindings = []model.Binding{b}
			doc.Rules[second].Status = doc.Rules[at].Status
			if c.scoped {
				doc.Rules[second].Scope = &model.RuleScope{Parts: []string{"web"}}
			}
			e := explainWorldOf(t, func(release map[string]string) {
				release[format.RulebookFile] = releaseJSON(bookText(t, doc))
				release["presets/"+tool+"/golangci.yml"] = "set\n"
			}, map[string]string{file: "own\n", ".golangci.yml": "own\n", ".gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nname: app\n")})
			if c.take != "" {
				takeInPin(t, e, c.take)
			}
			p := porttest.NewStandinPlugin()
			p.Facts.Tool, p.Facts.Targets = tool, []plugin.Target{plugin.Target(b.Target)}
			p.Facts.MembersAdd = []plugin.MembersAdd{{Key: key, Options: []string{"rules"}}}
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.Facts.Place = []string{"golangci.yml"}
			p.Facts.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "golangci.yml", Argv: []string{"--config", "{file}"}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			// the release's file holds both rules' options, the project's own one's
			p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				options := read
				if *req.Config[0].Data.Text == "set\n" {
					options = canon.Object{"rules": canon.Object{"a": canon.Bool(true), "b": canon.Bool(true)}}
				}
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: key, On: true, Value: canon.Bool(true), Options: options}}}, nil
			}
			e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
			e.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
			e.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
			e.PluginsOf().Install(string(e.root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
			ports := e.Ports()
			e.ask.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
			a := &e.ask.Plugins
			a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
			if _, err := e.explain(t, "", untooled); err != nil {
				t.Fatal(err)
			}
			got, err := e.explain(t, "", tool, key)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Observations) != 1 {
				t.Fatalf("observations = %+v, not read = %+v; want the one entry", got.Observations, got.NotRead)
			}
			if o := got.Observations[0]; (o.Word == model.ObservedAsSet) == followed {
				t.Errorf("explain: %q (%s), with the other followed: %v", o.Word, o.Reason, followed)
			}
			check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
			if err != nil {
				t.Fatal(err)
			}
			said := []string{}
			for _, f := range check.Findings {
				if strings.Contains(f.Msg, key) {
					said = append(said, f.Msg)
				}
			}
			if (len(said) > 0) != followed {
				t.Errorf("check found %q with the other followed: %v", said, followed)
			}
		})
	}
}
