package coreapi_test

import (
	"path"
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

// astGrepWorld is an explainWorld of files whose release binds go.errors.1 to
// ast-grep's no-eval at severity and ships that rule, with ast-grep's plugin
// installed.
func astGrepWorld(t *testing.T, severity model.Severity, files map[string]string, set ...func(*porttest.StandinPlugin)) *explained {
	t.Helper()
	const tool, rule = "ast-grep", "go.errors.1"
	doc := releasedBook(t)
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == rule })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Key, b.Rung, b.Severity = tool, "no-eval", 0, severity
	b.Value, b.Options = map[string]any{"pattern": "eval($A)"}, map[string]any{"language": "JavaScript"}
	for i := range doc.Rules {
		// no rule here turns on a kind: the pin names none
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
	}
	doc.Rules[at].Bindings = []model.Binding{b}
	e := explainWorldOf(t, func(release map[string]string) {
		release[format.RulebookFile] = releaseJSON(bookText(t, doc))
		release["presets/"+tool+"/rules.yml"] = strings.Replace(asSet, "warning", string(severity), 1)
	}, files)
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Targets = tool, []plugin.Target{plugin.Target(b.Target)}
	utils := "utilDirs"
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"sgconfig.yml", "sgconfig.yaml"}, Beside: []string{}, RuleFiles: &plugin.ConfigRules{
		Dirs: "ruleDirs", Utils: &utils, Ext: []string{".yml", ".yaml"}, As: "rules.yml", Unsure: []string{"languageGlobs"},
	}}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = ruleEntries
	// the preset as a line of the pin's change writes its one pattern
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		text := strings.Replace(asSet, "warning", string(severity), 1)
		for _, row := range in.Changed {
			if value, object := row.Value.(canon.Object); object {
				if pattern, said := value["pattern"].(canon.String); said {
					text = strings.Replace(text, "eval($A)", string(pattern), 1)
				}
			}
		}
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "rules.yml", Text: text, Role: plugin.RoleBuilt}}}, nil
	}
	p.Facts.Place = []string{"rules.yml"}
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"rules.yml"}}
	for _, f := range set {
		f(p)
	}
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
	e.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	e.PluginsOf().Install(string(e.root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
	ports := e.Ports()
	e.ask.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	a := &e.ask.Plugins
	a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
	// a rule asked fetches the release, which the check below reads of the cache
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	return e
}

// TestExplainSaysOfARuleFileWhatCheckSays: for the same rule file, explain's
// word of the rule is the one check's findings give.
// Risk: explain says as-set of a rule whose body was changed, which check
// fails.
func TestExplainSaysOfARuleFileWhatCheckSays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rule            string
		word            model.ObservationWord
		reason, finding string
		off             bool
		changed         string // the pattern a line of the pin's change gives
	}{
		"as the rulebook's": {rule: asSet, word: model.ObservedAsSet},
		"on, bound off":     {rule: asSet, off: true, reason: "binds it off", finding: "binds it off"},
		"stricter":          {rule: strings.Replace(asSet, "warning", "error", 1), word: model.ObservedTighter},
		"off":               {rule: strings.Replace(asSet, "warning", "off", 1), word: model.ObservedWeaker, finding: "no-eval is off"},
		"a lower severity":  {rule: strings.Replace(asSet, "warning", "hint", 1), reason: "a severity is no severity of the engine", finding: "severity"},
		"no such rule":      {rule: strings.Replace(asSet, "no-eval", "other", 1), word: model.ObservedAbsent, finding: "no-eval is not set"},
		"another pattern":   {rule: strings.Replace(asSet, "eval($A)", "zzz", 1), reason: "differs from the rulebook's rule: the value", finding: "differs from the rulebook's rule: the value"},
		"narrowed":          {rule: asSet + "ignores: src\n", reason: "differs from the rulebook's rule: the options", finding: "differs from the rulebook's rule: the options"},
		"the pin's pattern": {rule: strings.Replace(asSet, "eval($A)", "zzz", 1), changed: "zzz", word: model.ObservedAsSet},
		"the release's pattern, where the pin gives another": {rule: asSet, changed: "zzz", reason: "differs from the rulebook's rule: the value", finding: "differs from the rulebook's rule: the value"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			severity := model.SeverityWarning
			if c.off {
				severity = model.SeverityOff
			}
			e := astGrepWorld(t, severity, map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": c.rule})
			if c.changed != "" {
				line := `{"rule":"go.errors.1","tool":"ast-grep","key":"no-eval","value":{"pattern":"` + c.changed + `"},"reason":"r"}`
				e.files[".gragas/pin.json"] = strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change":[`+line+`],"tags":`, 1)
				e.Seed(string(e.root), e.files)
			}
			got, err := e.explain(t, "", "go.errors.1")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Observations) != 1 {
				t.Fatalf("observations = %+v, not read = %+v; want the one entry", got.Observations, got.NotRead)
			}
			if o := got.Observations[0]; o.Key != "no-eval" || o.Word != c.word || !strings.Contains(o.Reason, c.reason) {
				t.Errorf("%s: %q (%s), want %q %q", o.Key, o.Word, o.Reason, c.word, c.reason)
			}
			check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
			if err != nil {
				t.Fatal(err)
			}
			findings, rows := astGrepSays(check)
			if all := strings.Join(findings, "\n"); (c.finding == "") != (all == "") || !strings.Contains(all, c.finding) {
				t.Errorf("check found %q, rows %q; want %q", all, rows, c.finding)
			}
		})
	}
}

// TestExplainAsksALineOfARuleFileAboutTheGoverningConfigsFolder: a package with
// no config of its own is held by the root's rule files, so a line for the
// package's folder says nothing of them.
// Planted failure: the line is asked about the package's folder.
func TestExplainAsksALineOfARuleFileAboutTheGoverningConfigsFolder(t *testing.T) {
	t.Parallel()
	e := astGrepWorld(t, model.SeverityWarning, map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet})
	line := `{"rule":"go.errors.1","tool":"ast-grep","key":"no-eval","value":{"pattern":"zzz"},"reason":"r","in":["packages/a"]}`
	e.files[".gragas/pin.json"] = strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change":[`+line+`],"tags":`, 1)
	e.files["packages/a/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [go]\n")
	e.files["packages/a/main.txt"] = "x\n"
	e.Seed(string(e.root), e.files)
	got, err := coreapi.ExplainProject(t.Context(), e.Ports(), path.Join(string(e.root), "packages/a"), ".gragas/pin.json", []string{"go.errors.1"}, e.ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Unit != "packages/a" || len(got.Observations) != 1 || got.Observations[0].Word != model.ObservedAsSet {
		t.Errorf("explain of %q says %+v, not read = %+v; want the one entry as set", got.Unit, got.Observations, got.NotRead)
	}
	check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
	if err != nil {
		t.Fatal(err)
	}
	if findings, rows := astGrepSays(check); len(findings) != 0 {
		t.Errorf("check found %q, rows %q; want none", findings, rows)
	}
}

// TestExplainLeadsALineOfEachToolsFileToItsRule: for each tool that has a
// plugin, the key of a line of its placed or installed file leads to the rule
// behind it and how it stands; a file the release places and the tool is run
// with is the one read.
// Risk: explain reads the project's own file where check reads the placed one.
func TestExplainLeadsALineOfEachToolsFileToItsRule(t *testing.T) {
	t.Parallel()
	const rule, key = "go.errors.1", "no-eval"
	for name, c := range map[string]struct {
		tool, file, own string
	}{
		"golangci-lint, placed": {tool: "golangci-lint", file: ".gragas/presets/golangci-lint/golangci.yml", own: ".golangci.yml"},
		"eslint":                {tool: "eslint", file: "eslint.config.js"},
		"tsc":                   {tool: "tsc", file: "tsconfig.json"},
		"conftest":              {tool: "conftest", file: "conftest.toml"},
	} {
		// the entry as the release sets it, and as a line of the pin's change does
		for _, changed := range []bool{false, true} {
			config, called := "set\n", name
			if changed {
				config, called = "changed\n", name+", a value the pin gives"
			}
			t.Run(called, func(t *testing.T) {
				t.Parallel()
				doc := releasedBook(t)
				at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == rule })
				b := doc.Rules[at].Bindings[0]
				b.Tool, b.Key, b.Rung, b.Value, b.Options = c.tool, key, 0, true, nil
				for i := range doc.Rules {
					doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
					if doc.Rules[i].Origin == model.Imported {
						doc.Rules[i].Origin = model.Authored
					}
				}
				doc.Rules[at].Bindings = []model.Binding{b}
				files := map[string]string{c.file: config}
				if c.own != "" {
					files[c.own] = "own\n"
				}
				e := explainWorldOf(t, func(release map[string]string) {
					release[format.RulebookFile] = releaseJSON(bookText(t, doc))
					release["presets/"+c.tool+"/golangci.yml"] = "set\n"
				}, files)
				p := porttest.NewStandinPlugin()
				p.Facts.Tool, p.Facts.Targets = c.tool, []plugin.Target{plugin.Target(b.Target)}
				p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: c.tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
				if c.own != "" {
					p.Facts.Place = []string{"golangci.yml"}
					p.Facts.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "golangci.yml", Argv: []string{"--config", "{file}"}}}
				}
				if c.tool == "tsc" {
					p.Facts.Config = &plugin.ToolConfig{Files: []string{c.file}, Beside: []string{}}
				}
				p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
				p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					text := *req.Config[0].Data.Text
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: key, On: text != "own\n", Value: canon.Bool(text != "changed\n"), Options: canon.Object{}}}}, nil
				}
				e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
				e.SeedTool(c.tool, model.Found{Path: "/tools/" + c.tool, Version: "1.1.0"})
				e.SeedStep(c.tool, plugin.Result{Kind: plugin.KindRun})
				e.PluginsOf().Install(string(e.root), model.PluginRef{Name: c.tool, Version: "1.0.0"}, p)
				ports := e.Ports()
				e.ask.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
				a := &e.ask.Plugins
				a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
				if changed {
					line := `{"rule":"` + rule + `","tool":"` + c.tool + `","key":"` + key + `","value":false,"reason":"r"}`
					e.files[".gragas/pin.json"] = strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change":[`+line+`],"tags":`, 1)
					e.Seed(string(e.root), e.files)
				}
				if _, err := e.explain(t, "", untooled); err != nil {
					t.Fatal(err)
				}
				got, err := e.explain(t, "", c.tool, key)
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Observations) != 1 {
					t.Fatalf("observations = %+v, not read = %+v; want the one entry", got.Observations, got.NotRead)
				}
				if o := got.Observations[0]; o.Word != model.ObservedAsSet || !slices.Contains(o.Rules, rule) {
					t.Errorf("%s: %q (%s), rules %v; want as-set of %s", o.Key, o.Word, o.Reason, o.Rules, rule)
				}
			})
		}
	}
}
