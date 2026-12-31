package coreapi_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// ownCheckFiles are the project's checks file with one entry, for rule, and the
// hook that runs it.
func ownCheckFiles(rule string) map[string]string {
	return map[string]string{
		checksFile:        `{"checks":[{"command":"make errors","rule":"` + rule + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n",
		".husky/pre-push": "make errors\n",
	}
}

// boundAt is a must rule in force bound to key k of tool at each of targets.
func boundAt(id, tool string, targets ...model.TargetType) model.Rule {
	return changed(rule(id, "active", tool, "k"), func(r *model.Rule) {
		of := r.Bindings[0]
		r.Bindings = nil
		for _, target := range targets {
			of.Target = target
			r.Bindings = append(r.Bindings, of)
		}
	})
}

// TestAnOwnCheckStandsInForARuleNoReleaseShips: a tool holds no rule by a
// binding at a target its plugin does not serve, so the project's own check of
// such a rule counts. At a served target too, the tool holds the rule and the
// entry has no effect.
//
// Risk: the project is told that a tool holds a rule nothing judges, and the
// check it wrote for the rule is passed over.
func TestAnOwnCheckStandsInForARuleNoReleaseShips(t *testing.T) {
	t.Parallel()
	const id = "go.errors.2"
	for name, c := range map[string]struct {
		targets []model.TargetType
		want    model.HeldState
		own     []string
	}{
		"at config alone": {[]model.TargetType{"config"}, model.HeldIsWired, []string{id}},
		"at source too":   {[]model.TargetType{"config", "source"}, model.HeldIsNoEffect, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := servedAtSource(t, goRules(boundAt(id, "lint-a", c.targets...)), []plugin.Entry{{Key: "k", On: true}}, ownCheckFiles(id))
			names := coreapi.ProjectNames{Checks: checksFile}
			var err error
			if l.Records, err = project.ReadRecords(w.Ports().Tree, l, project.Names(names)); err != nil {
				t.Fatal(err)
			}
			a.Files.Checks = checksFile
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{id + " " + string(c.want)}; !slices.Equal(heldStates(got), want) {
				t.Errorf("the project's checks are %q, want %q", heldStates(got), want)
			}
			if own := got.HeldByOwnCheck(); !slices.Equal(own, c.own) {
				t.Errorf("held by the project's own check %q, want %q", own, c.own)
			}
			if said := ofKind(got, model.GateNotJudged); len(said) > 0 {
				t.Errorf("not judged %+v, want none", said)
			}
		})
	}
}

// TestARuleNoReleaseShipsIsCountedAsNotCompared: no config is compared with a
// binding at a target the tool's plugin does not serve, and the line that counts
// the rules not compared counts its rule.
//
// Risk: the count says that every rule was compared, one no release ships among
// them.
func TestARuleNoReleaseShipsIsCountedAsNotCompared(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		targets []model.TargetType
		want    string
	}{
		"at config alone": {[]model.TargetType{"config"}, "tool rules: 1 of the 2 rules bound to a tool was not compared with this project's own config (lint-a 1). "},
		"at source too":   {targets: []model.TargetType{"config", "source"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rules := goRules(boundAt("go.errors.1", "lint-a", "source"), boundAt("go.errors.2", "lint-a", c.targets...))
			w, l, a := servedAtSource(t, rules, []plugin.Entry{{Key: "k", On: true}}, nil)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			rows := notCheckedWith(got, "tool rules: ")
			switch {
			case c.want == "" && len(rows) > 0:
				t.Errorf("rows %+v, want none", rows)
			case c.want != "" && (len(rows) != 1 || !strings.HasPrefix(rows[0].Msg, c.want)):
				t.Errorf("rows %+v, want one that starts %q", rows, c.want)
			}
		})
	}
}

// TestStatusAndExplainSayNoToolHoldsARuleNoReleaseShips: as check has it, the
// project's own check of such a rule is wired in explain and in status, and
// explain names no tool that holds the rule. With the readers refused nobody
// knows what a tool holds, and the check stands in for none.
//
// Risk: one of them says a tool holds the rule, and the project drops the check
// that alone holds it.
func TestStatusAndExplainSayNoToolHoldsARuleNoReleaseShips(t *testing.T) {
	t.Parallel()
	const tool = "lint-b"
	for name, c := range map[string]struct {
		target model.TargetType
		want   model.HeldState
		held   int
	}{
		"at config": {"config", model.HeldIsWired, 0},
		"at source": {"source", model.HeldIsNoEffect, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := ownCheckFiles(untooled)
			files["b.json"] = "{}\n"
			e := explainWorldOfBook(t, func(b *model.Book) {
				at := slices.IndexFunc(b.Rules, func(r model.Rule) bool { return r.ID == untooled })
				b.Rules[at].Bindings = boundAt(untooled, tool, c.target).Bindings
			}, func(release map[string]string) {
				release["plugins/"+tool+"/1.0.0/"+pluginbundle.ManifestFile] = coreapi.TabledManifest(tool)
				release["plugins/"+tool+"/1.0.0/"+pluginbundle.ModuleFile] = "module"
			}, files)
			p := servedBy(e.World, e.root, "b-lint", "1.0.0", tool)
			p.Facts.Targets = []plugin.Target{plugin.TargetSource}
			e.ask.Files.Checks = checksFile
			e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
			ports, plugins := e.Ports(), &e.ask.Plugins
			plugins.Steps, plugins.Sandbox, plugins.FileJournal, plugins.Clock = ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, ports.Clock
			e.ask.Readers.Rows = []coreapi.Reader{{Tool: tool, Files: []string{"b.json"}, Kind: "entries"}}

			got, err := e.explain(t, "", untooled)
			if err != nil || got.Says == nil {
				t.Fatalf("explain of the rule = %+v, %v", got, err)
			}
			if rows := got.Says.ProjectChecks; len(rows) != 1 || rows[0].State != c.want {
				t.Errorf("explain's checks = %+v, want one that is %s", rows, c.want)
			}
			if len(got.Says.HeldBy) != c.held {
				t.Errorf("explain has the rule held by %+v, want %d tools", got.Says.HeldBy, c.held)
			}
			got, err = e.explain(t, "", "a/x.go")
			if err != nil {
				t.Fatal(err)
			}
			at := slices.IndexFunc(got.Rules, func(r model.PathRule) bool { return r.Rule == untooled })
			if at < 0 || len(got.Rules[at].HeldBy) != c.held {
				t.Errorf("the path's rules = %+v, want %s held by %d tools", got.Rules, untooled, c.held)
			}

			ask := coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: e.Ports().Schema}
			for _, r := range []struct {
				claim, refused string
				want           model.HeldState
			}{
				{"the readers are read", "", c.want},
				{"the readers are refused", "audit/readers.json: made up", model.HeldIsNoEffect},
			} {
				refused, want := r.refused, r.want
				ask.Readers.Refused = refused
				status, err := coreapi.StatusAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", ask)
				if err != nil {
					t.Fatal(err)
				}
				if rows := status.ProjectChecks; len(rows) != 1 || rows[0].State != want {
					t.Errorf("with the readers refused as %q status's checks = %+v, want one that is %s", refused, rows, want)
				}
			}
		})
	}
}

// pluginReadWorld is an explainWorld whose rule untooled is bound to key k of
// lint-b at target. No row of the readers table reads the tool: its installed
// plugin alone does, from b.json, and serves source alone. The release holds
// the plugin's manifest where one is given. asked are the targets the plugin
// was asked for the entries of.
func pluginReadWorld(t *testing.T, target model.TargetType, manifest string, files map[string]string) (e *explained, asked *[]plugin.Target) {
	t.Helper()
	const tool = "lint-b"
	files["b.json"] = "{}\n"
	e = explainWorldOfBook(t, func(b *model.Book) {
		at := slices.IndexFunc(b.Rules, func(r model.Rule) bool { return r.ID == untooled })
		b.Rules[at].Bindings = boundAt(untooled, tool, target).Bindings
	}, func(release map[string]string) {
		if manifest != "" {
			release["plugins/"+tool+"/1.0.0/"+pluginbundle.ManifestFile] = manifest
			release["plugins/"+tool+"/1.0.0/"+pluginbundle.ModuleFile] = "module"
		}
	}, files)
	p := servedBy(e.World, e.root, "b-lint", "1.0.0", tool)
	p.Facts.Targets = []plugin.Target{plugin.TargetSource}
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"b.json"}, Beside: []string{}}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	asked = &[]plugin.Target{}
	p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		*asked = append(*asked, req.Target)
		return plugin.EntriesResponse{Entries: []plugin.Entry{}}, nil
	}
	e.ask.Files.Checks = checksFile
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.5.0"})
	e.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	ports, plugins := e.Ports(), &e.ask.Plugins
	plugins.Plugins, plugins.Steps, plugins.Sandbox, plugins.FileJournal, plugins.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
	return e, asked
}

// TestStatusSaysItDoesNotKnowWhatAPluginAloneReads: status opens no plugin, so
// of a rule whose tool a plugin alone may read it says that it is not known
// whether the project's own check counts. What it knows without one it says as
// check does: a check that is not wired, a target no release ships, and a tool
// whose plugin in the release reads no config.
//
// Risk: status says the project's own check holds the rule, and check says it
// has no effect.
func TestStatusSaysItDoesNotKnowWhatAPluginAloneReads(t *testing.T) {
	t.Parallel()
	tabled := coreapi.TabledManifest("lint-b")
	unread := strings.NewReplacer(`"config": {"files": ["b.json"]}, `, "", `"provides": ["entries"]`, `"provides": ["findings"]`).Replace(tabled)
	for name, c := range map[string]struct {
		target          model.TargetType
		manifest, hook  string
		status, explain model.HeldState
	}{
		"the release holds its plugin": {"source", tabled, "make errors\n", model.HeldIsNotKnown, model.HeldIsNoEffect},
		"the release holds none":       {"source", "", "make errors\n", model.HeldIsNotKnown, model.HeldIsNoEffect},
		"a check that is not wired":    {"source", tabled, "echo\n", model.HeldIsMissing, model.HeldIsMissing},
		"at a target not served":       {"config", tabled, "make errors\n", model.HeldIsWired, model.HeldIsWired},
		"its plugin reads no config":   {"source", unread, "make errors\n", model.HeldIsWired, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := ownCheckFiles(untooled)
			files[".husky/pre-push"] = c.hook
			e, _ := pluginReadWorld(t, c.target, c.manifest, files)
			// a rule asked fetches the release, which status reads of the cache
			got, err := e.explain(t, "", untooled)
			if err != nil || got.Says == nil {
				t.Fatalf("explain of the rule = %+v, %v", got, err)
			}
			if rows := got.Says.ProjectChecks; c.explain != "" && (len(rows) != 1 || rows[0].State != c.explain) {
				t.Errorf("explain's checks = %+v, want one that is %s", rows, c.explain)
			}
			status, err := coreapi.StatusAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json",
				coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: e.Ports().Schema})
			if err != nil {
				t.Fatal(err)
			}
			rows := status.ProjectChecks
			if len(rows) != 1 || rows[0].State != c.status {
				t.Fatalf("status's checks = %+v, want one that is %s", rows, c.status)
			}
			if said := strings.Contains(rows[0].Why, "opens no plugin"); said != (c.status == model.HeldIsNotKnown) {
				t.Errorf("status's why = %q, want it said that no plugin is opened: %v", rows[0].Why, !said)
			}
			if own := model.HeldByOwnCheck(rows); (len(own) == 1) != (c.status == model.HeldIsWired) {
				t.Errorf("held by the project's own check %q with a row that is %s", own, rows[0].State)
			}
		})
	}
}

// TestExplainLooksForNoEntryAtATargetThePluginDoesNotServe: no release ships
// such an entry, so the config is not read for it, it is not called absent, and
// asked by its key it is said to be shipped by no release.
//
// Risk: the project is told to add a line that no release asks for.
func TestExplainLooksForNoEntryAtATargetThePluginDoesNotServe(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		target model.TargetType
		asked  []plugin.Target
		words  []model.ObservationWord
	}{
		"at config": {"config", nil, nil},
		"at source": {"source", []plugin.Target{plugin.TargetSource}, []model.ObservationWord{model.ObservedAbsent}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e, asked := pluginReadWorld(t, c.target, "", map[string]string{})
			got, err := e.explain(t, "", untooled)
			if err != nil || len(got.NotRead) > 0 {
				t.Fatalf("explain of the rule = %+v, %v", got, err)
			}
			var words []model.ObservationWord
			for _, o := range got.Observations {
				words = append(words, o.Word)
			}
			if !slices.Equal(words, c.words) {
				t.Errorf("the rule's entries = %+v, want the words %q", got.Observations, c.words)
			}
			entry, err := e.explain(t, "", "lint-b", "k")
			if err != nil || len(entry.Observations) != 1 {
				t.Fatalf("explain of the entry = %+v, %v; want one", entry, err)
			}
			o := entry.Observations[0]
			if shipped := !strings.Contains(o.Text, "no release ships this entry (lint-b)"); shipped != (c.words != nil) || o.Word == model.ObservedUnmapped || !slices.Equal(o.Rules, []model.RuleID{untooled}) {
				t.Errorf("the entry = %+v, want it of %s and shipped: %v", o, untooled, c.words != nil)
			}
			if at := slices.Compact(slices.Clone(*asked)); !slices.Equal(at, c.asked) {
				t.Errorf("the plugin was asked for %q, want %q", at, c.asked)
			}
		})
	}
}
