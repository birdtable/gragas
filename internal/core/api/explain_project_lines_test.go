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

// lineTool is the part of a plugin's shipped manifest that decides which file
// explain reads for its tool.
type lineTool struct {
	tool   string
	target plugin.Target
	// placed is the file the tool is run with by argument, "" for a tool that
	// reads a config of the project's.
	placed string
	// config are the manifest's config files.
	config []string
	// file holds the line: the placed file, or the one init installs.
	file    string
	extends bool
}

const (
	lineRule = "go.errors.1"
	lineKey  = "no-eval"
	lineWhy  = "a line of a config has to lead here"
)

// lineWorld is an explainWorld whose release binds lineRule, with a reason, to
// lineKey of c's tool, whose file holds that line.
func lineWorld(t *testing.T, c lineTool) *explained {
	t.Helper()
	doc := releasedBook(t)
	doc.Identity.Extends, doc.Exclusions = nil, nil
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == lineRule })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Target, b.Key, b.Rung, b.Value, b.Options = c.tool, model.TargetType(c.target), lineKey, 0, true, nil
	for i := range doc.Rules {
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
	}
	doc.Rules[at].Bindings = []model.Binding{b}
	doc.Rules[at].Reasoning = &model.Reasoning{Definition: lineWhy}

	const line = lineKey + "\n"
	files := map[string]string{}
	if c.placed != "" {
		files[".gragas/presets/"+c.tool+"/"+c.placed] = line
		// the project's own file holds another line, which is not the one asked
		if len(c.config) > 0 {
			files[c.config[0]] = "another\n"
		}
	} else {
		files[c.file] = line
	}
	e := explainWorldOf(t, func(release map[string]string) {
		release[format.RulebookFile] = releaseJSON(bookText(t, doc))
		if c.placed != "" {
			release["presets/"+c.tool+"/"+c.placed] = line
		}
	}, files)

	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends = c.tool, c.extends
	p.Facts.Targets = []plugin.Target{c.target}
	p.Facts.Build, p.Facts.Place, p.Facts.Setting, p.Facts.Config = nil, nil, nil, nil
	if c.placed != "" {
		p.Facts.Place = []string{c.placed}
		p.Facts.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: c.placed, Argv: []string{"--config", "{file}"}}}
	}
	if len(c.config) > 0 {
		p.Facts.Config = &plugin.ToolConfig{Files: c.config, Beside: []string{}}
	}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: c.tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	// an entry for each line of the file asked about, so only the file read
	// can give the line
	p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		out := plugin.EntriesResponse{Entries: []plugin.Entry{}}
		for l := range strings.FieldsSeq(*req.Config[0].Data.Text) {
			out.Entries = append(out.Entries, plugin.Entry{Key: l, On: true, Value: canon.Bool(true), Options: canon.Object{}})
		}
		return out, nil
	}
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.SeedTool(c.tool, model.Found{Path: "/tools/" + c.tool, Version: "1.1.0"})
	e.SeedStep(c.tool, plugin.Result{Kind: plugin.KindRun})
	e.PluginsOf().Install(string(e.root), model.PluginRef{Name: c.tool, Version: "1.0.0"}, p)
	ports := e.Ports()
	e.ask.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	a := &e.ask.Plugins
	a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
	// a rule asked fetches the release, which the questions after read of the cache
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	return e
}

// leadsToRuleAndReason asks e for the line of tool, then for the rule it led
// to, whose answer holds the reason.
func leadsToRuleAndReason(t *testing.T, e *explained, tool string) {
	t.Helper()
	got, err := e.explain(t, "", tool, lineKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Observations) != 1 {
		t.Fatalf("observations = %+v, not read = %+v; want the one entry", got.Observations, got.NotRead)
	}
	o := got.Observations[0]
	if o.Word == model.ObservedUnmapped || o.Word == model.ObservedAbsent || !slices.Equal(o.Rules, []model.RuleID{lineRule}) {
		t.Fatalf("%s: %q (%s), rules %v; want the line held by %s", o.Key, o.Word, o.Reason, o.Rules, lineRule)
	}
	why, err := e.explain(t, "", string(o.Rules[0]))
	if err != nil {
		t.Fatal(err)
	}
	if why.Says == nil || why.Says.Reasoning == nil || why.Says.Reasoning.Definition != lineWhy {
		t.Errorf("says %+v, want the rule's reason", why.Says)
	}
}

// TestExplainLeadsALineToItsRuleAndReason: for each tool, a line of its placed
// or installed file leads to the rule behind it and why the rule holds.
// Risk: a tool's lines lead nowhere and no test of that tool says so.
func TestExplainLeadsALineToItsRuleAndReason(t *testing.T) {
	t.Parallel()
	// ast-grep keeps each rule in a file of its own and has a test below
	lineTools := []lineTool{
		{tool: "actionlint", target: "source", placed: "actionlint.yaml", config: []string{".github/actionlint.yaml", ".github/actionlint.yml"}},
		{tool: "agnix", target: "prose", placed: "shared.agnix.toml", config: []string{".agnix.toml"}},
		{tool: "commitlint", target: "source", config: []string{".commitlintrc", ".commitlintrc.json", ".commitlintrc.yaml", ".commitlintrc.yml", ".commitlintrc.js", ".commitlintrc.cjs", ".commitlintrc.mjs", "commitlint.config.js", "commitlint.config.cjs", "commitlint.config.mjs", ".commitlintrc.ts", ".commitlintrc.cts", ".commitlintrc.mts", "commitlint.config.ts", "commitlint.config.cts", "commitlint.config.mts"}, file: ".commitlintrc.json", extends: true},
		{tool: "conftest", target: "config", config: []string{"conftest.toml"}, file: "conftest.toml"},
		{tool: "cspell", target: "source", config: []string{".cspell.json", "cspell.json"}, file: "cspell.json", extends: true},
		{tool: "dependency-cruiser", target: "source", config: []string{".dependency-cruiser.json", ".dependency-cruiser.js"}, file: ".dependency-cruiser.json", extends: true},
		{tool: "eslint", target: "source", config: []string{"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", "eslint.config.ts", "eslint.config.mts", "eslint.config.cts"}, file: "eslint.config.js", extends: true},
		{tool: "gitleaks", target: "source", config: []string{".gitleaks.toml"}, file: ".gitleaks.toml", extends: true},
		{tool: "golangci-lint", target: "source", placed: ".golangci.yml", config: []string{".golangci.json", ".golangci.toml", ".golangci.yaml", ".golangci.yml"}},
		{tool: "html-validate", target: "source", config: []string{".htmlvalidate.json", ".htmlvalidate.mjs", ".htmlvalidate.cjs", ".htmlvalidate.js"}, file: ".htmlvalidate.mjs", extends: true},
		{tool: "jscpd", target: "source", placed: "jscpd.json", config: []string{".jscpd.json"}},
		{tool: "knip", target: "source", placed: "knip.json", config: []string{"knip.json", ".knip.json"}},
		{tool: "lychee", target: "prose", placed: "shared.lychee.toml", config: []string{"lychee.toml"}},
		{tool: "markdownlint-cli2", target: "source", config: []string{".markdownlint-cli2.jsonc"}, file: ".markdownlint-cli2.jsonc", extends: true},
		{tool: "oasdiff", target: "api-spec", placed: "oasdiff-severity-levels.txt", config: []string{"oasdiff.yaml"}},
		{tool: "prettier", target: "source", config: []string{".prettierrc", ".prettierrc.json", "package.json"}, file: ".prettierrc"},
		{tool: "rulebook-checks", target: "config", placed: "checks.json"},
		{tool: "spectral", target: "api-spec", placed: "spectral.yaml", config: []string{".spectral.yaml", "spectral.yaml"}},
		{tool: "squawk", target: "migration", placed: "squawk.toml", config: []string{".squawk.toml"}},
		{tool: "stylelint", target: "source", config: []string{".stylelintrc", ".stylelintrc.json", ".stylelintrc.yaml", ".stylelintrc.yml", ".stylelintrc.js", ".stylelintrc.cjs", ".stylelintrc.mjs", "stylelint.config.js", "stylelint.config.cjs", "stylelint.config.mjs"}, file: "stylelint.config.mjs", extends: true},
		{tool: "syncpack", target: "source", placed: "syncpackrc.json", config: []string{".syncpackrc", ".syncpackrc.json"}},
		{tool: "tsc", target: "source", config: []string{"tsconfig.json"}, file: "tsconfig.json", extends: true},
		{tool: "vale", target: "prose", placed: "shared.vale.ini", config: []string{".vale.ini"}},
		{tool: "vitest", target: "source", config: []string{"vitest.config.ts", "vite.config.ts"}, file: "vitest.config.ts"},
		{tool: "zizmor", target: "source", placed: "zizmor.yml", config: []string{".github/zizmor.yml", "zizmor.yml"}},
	}
	for _, c := range lineTools {
		t.Run(c.tool, func(t *testing.T) {
			t.Parallel()
			leadsToRuleAndReason(t, lineWorld(t, c), c.tool)
		})
	}
}

// TestExplainLeadsAnAstGrepRuleToItsRuleAndReason: the same for ast-grep, whose
// line is a rule file's id.
// Risk: the key of a rule file leads nowhere, though the rule's id does.
func TestExplainLeadsAnAstGrepRuleToItsRuleAndReason(t *testing.T) {
	t.Parallel()
	e := astGrepWorld(t, model.SeverityWarning, map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet})
	got, err := e.explain(t, "", "ast-grep", lineKey)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Observations) != 1 || !slices.Equal(got.Observations[0].Rules, []model.RuleID{lineRule}) {
		t.Fatalf("observations = %+v, not read = %+v; want the entry of %s", got.Observations, got.NotRead, lineRule)
	}
	why, err := e.explain(t, "", lineRule)
	if err != nil {
		t.Fatal(err)
	}
	if why.Says == nil || why.Says.Reasoning == nil {
		t.Errorf("says %+v, want the rule's reason", why.Says)
	}
}
