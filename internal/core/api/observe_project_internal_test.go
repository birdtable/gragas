package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// lineEntries stands for a tool's plugin: each line of a config is the key of
// one entry that is on.
func lineEntries(string) (audit.EntriesCall, string, string) {
	return func(_ context.Context, in plugin.PlanRequest) (plugin.EntriesResponse, error) {
		var out plugin.EntriesResponse
		for key := range strings.FieldsSeq(*in.Config[0].Data.Text) {
			if key != "dirs:" && key != "-" && !strings.HasPrefix(key, "rules") {
				out.Entries = append(out.Entries, plugin.Entry{Key: key, On: true})
			}
		}
		return out, nil
	}, "", ""
}

func entryKeys(entries []plugin.Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Key)
	}
	return out
}

// TestObserveReadsTheConfigThatApplies: the placed file the tool is run with,
// else the nearest of the tool's names from the unit up. Risk: check reads a
// config the tool never runs on, and says a rule is held that is not.
func TestObserveReadsTheConfigThatApplies(t *testing.T) {
	t.Parallel()
	placing := plugin.Tool{Tool: "lint", Config: &plugin.ToolConfig{Files: []string{"lint.yml"}, Beside: []string{"lint.toml"}},
		Setting: &plugin.Setting{Argv: &plugin.SettingArgv{File: "set.yml"}}}
	own := plugin.Tool{Tool: "lint", Config: placing.Config}
	for name, c := range map[string]struct {
		manifest   plugin.Tool
		files      map[string]string
		file, key  string
		uncompared string
		missing    string
	}{
		"the placed file":              {manifest: placing, files: map[string]string{".gragas/presets/lint/set.yml": "placed", "lint.yml": "own"}, file: ".gragas/presets/lint/set.yml", key: "placed"},
		"nothing placed":               {manifest: placing, files: map[string]string{"lint.yml": "own"}, file: "lint.yml", key: "own"},
		"the nearest":                  {manifest: own, files: map[string]string{"lint.yml": "root", "a/lint.yml": "unit"}, file: "a/lint.yml", key: "unit"},
		"one above the unit":           {manifest: own, files: map[string]string{"lint.yml": "root", "a/x": ""}, file: "lint.yml", key: "root"},
		"a name read instead":          {manifest: own, files: map[string]string{"lint.yml": "root", "a/lint.toml": "x"}, uncompared: "a/lint.toml is there"},
		"no config":                    {manifest: own, files: map[string]string{"a/x": ""}, file: "lint.yml", missing: "there is no lint.yml"},
		"another case beside a config": {manifest: own, files: map[string]string{"lint.yml": "root", "a/Lint.yml": "unit"}, uncompared: "by case alone"},
		"another letter case":          {manifest: own, files: map[string]string{"a/Lint.yml": "unit"}, uncompared: "by case alone"},
		"a manifest of no file":        {manifest: plugin.Tool{Tool: "lint"}, files: map[string]string{"a/x": ""}, uncompared: "names no config file"},
	} {
		w := porttest.NewWorld(t)
		r := toolReader{tree: w.Ports().Tree, l: project.Loaded{Root: w.Seed("/proj", c.files), PinPath: ".gragas/pin.json"}, manifest: c.manifest, entries: lineEntries}
		got, err := r.observe(t.Context(), "a", plugin.TargetSource)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var files, keys []string
		if c.uncompared == "" {
			files = []string{c.file}
			if c.missing == "" {
				keys = []string{c.key}
			}
		}
		if got.Missing != c.missing || !slices.Equal(got.Files, files) || !slices.Equal(entryKeys(got.Entries), keys) ||
			!strings.Contains(got.Uncompared, c.uncompared) || (c.uncompared == "") != (got.Uncompared == "") {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// TestObserveReadsTheRuleFilesAConfigNames: the rules of each named folder, and
// a folder that is not there said by name. Risk: a rule file that is gone, or a
// folder nobody read, passes without a word.
func TestObserveReadsTheRuleFilesAConfigNames(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{"a/sg.yml": "dirs:\n  - rules\n  - gone\n", "a/rules/a.yml": "one", "a/rules/b.txt": "two"})
	r := toolReader{tree: w.Ports().Tree, l: project.Loaded{Root: root, PinPath: ".gragas/pin.json"}, entries: lineEntries,
		manifest: plugin.Tool{Tool: "sg", Config: &plugin.ToolConfig{Files: []string{"sg.yml"},
			RuleFiles: &plugin.ConfigRules{Dirs: "dirs", Ext: []string{".yml"}, As: "rule.yml"}}}}
	got, err := r.observe(t.Context(), "a", plugin.TargetSource)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(entryKeys(got.Entries), []string{"one"}) || !slices.Equal(got.Files, []string{"a/sg.yml", "a/rules/a.yml"}) ||
		len(got.Unread) != 1 || !strings.Contains(got.Unread[0], "gone") {
		t.Errorf("got %+v", got)
	}
}

// TestExpectedReadsTheReleasesOwnPreset: what is expected comes from the
// preset the release holds. Risk: a project's edit of its placed file becomes
// what is expected of it.
func TestExpectedReadsTheReleasesOwnPreset(t *testing.T) {
	t.Parallel()
	r := toolReader{entries: lineEntries, manifest: plugin.Tool{Tool: "lint", Place: []string{"set.yml", "other"},
		Setting: &plugin.Setting{Argv: &plugin.SettingArgv{File: "set.yml"}}}}
	got, err := r.expected(t.Context(), plugin.TargetSource, map[string][]byte{"set.yml": []byte("shipped")})
	if err != nil || got.Uncompared != "" || !slices.Equal(entryKeys(got.Entries), []string{"shipped"}) {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, err = r.expected(t.Context(), plugin.TargetSource, nil); err != nil || !strings.Contains(got.Uncompared, "set.yml") {
		t.Errorf("a release without the preset: got %+v, %v", got, err)
	}
}

// TestExpectedReadsTheFileAnAtSettingNames: a tool that places two files and
// names one by a key of its own config is compared with that one. Risk: the
// tool is said to have no file in the release, and no value of it is held.
func TestExpectedReadsTheFileAnAtSettingNames(t *testing.T) {
	t.Parallel()
	r := toolReader{entries: lineEntries, manifest: plugin.Tool{Tool: "spell", Place: []string{"words.txt", "spell.json"},
		Setting: &plugin.Setting{At: &plugin.SettingAt{File: "spell.json", At: "/import", Form: plugin.WiringFormList}}}}
	for _, shipped := range []string{"level-5", "level-6"} {
		got, err := r.expected(t.Context(), plugin.TargetSource, map[string][]byte{"words.txt": []byte("word"), "spell.json": []byte(shipped)})
		if err != nil || got.Uncompared != "" || !slices.Equal(got.Files, []string{"spell.json"}) || !slices.Equal(entryKeys(got.Entries), []string{shipped}) {
			t.Errorf("with %s shipped: got %+v, %v", shipped, got, err)
		}
	}
}

// TestBoundInJoinsTheBindingsOfOneEntry: one entry for a tool, target and key,
// with each rule behind it. Risk: two rules on one linter become two entries,
// each held against half of what the release sets.
func TestBoundInJoinsTheBindingsOfOneEntry(t *testing.T) {
	t.Parallel()
	bind := func(key string, rung model.Rung, severity model.Severity) model.Binding {
		return model.Binding{Tool: "lint", Target: model.TargetType("source"), Key: key, Rung: rung, Severity: severity}
	}
	rule := func(id string, bs ...model.Binding) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Bindings: bs}
	}
	book := model.Book{Rules: []model.Rule{
		rule("go.a.1", bind("k", 1, model.SeverityOff)),
		rule("go.a.2", bind("k", 2, "warning"), bind("review", model.MaxRung, "warning")),
		rule("ts.a.1", bind("other", 1, "warning")),
	}}
	got := boundIn(book, func(r model.Rule, _ model.Binding) bool { return r.ID != "ts.a.1" })
	if len(got) != 1 || got[0].Key != "k" || !got[0].On || !slices.Equal(got[0].Rules, []model.RuleID{"go.a.1", "go.a.2"}) {
		t.Errorf("got %+v", got)
	}
}

// TestHeldFindingsNeverSayHeldWhereNothingWasRead: each word as check says it.
// Risk: an unread file or a fault of the release reads as the project's
// finding, or as a rule that is held.
func TestHeldFindingsNeverSayHeldWhereNothingWasRead(t *testing.T) {
	t.Parallel()
	on := []plugin.Entry{{Key: "k", On: true}}
	off := []plugin.Entry{{Key: "k"}}
	bound := func(isOn bool) []boundEntry {
		return []boundEntry{{Tool: "lint", Key: "k", On: isOn, Rules: []model.RuleID{"a.b.1"}}}
	}
	// an entry that refers to a utility, by the file or by itself
	uses := func(severity plugin.Severity, local canon.Value) []plugin.Entry {
		o := canon.Object{"matches": canon.String("helper")}
		if local != nil {
			o["utils"] = local
		}
		return []plugin.Entry{{Key: "k", On: true, Severity: &severity, Options: o}}
	}
	ref, own := uses(plugin.SeverityError, nil), uses(plugin.SeverityError, canon.Object{"helper": canon.Object{}})
	in := func(entries []plugin.Entry) toolConfig {
		return toolConfig{Entries: entries, Utils: "utilDirs", Files: []string{"sgconfig.yml"}}
	}
	for name, c := range map[string]struct {
		boundOn            bool
		want, got          toolConfig
		finding, unchecked string
	}{
		"a utility of the project's": {boundOn: true, want: toolConfig{Entries: ref}, got: in(ref), unchecked: "k refers to helper"},
		"its own utility":            {boundOn: true, want: toolConfig{Entries: own}, got: in(own)},
		"weaker with a utility":      {boundOn: true, want: toolConfig{Entries: ref}, got: in(uses(plugin.SeverityWarning, nil)), finding: "k is weaker"},
		"held":                       {boundOn: true, want: toolConfig{Entries: on}, got: toolConfig{Entries: on}},
		"off":                        {boundOn: true, want: toolConfig{Entries: on}, got: toolConfig{Entries: off}, finding: "k is off"},
		"absent":                     {boundOn: true, want: toolConfig{Entries: on}, finding: "k is not set"},
		"absent beside unread":       {boundOn: true, want: toolConfig{Entries: on}, got: toolConfig{Unread: []string{"x was not read"}}, unchecked: "x was not read"},
		"held in an unsure config":   {boundOn: true, want: toolConfig{Entries: on}, got: toolConfig{Entries: on, Unsure: "c sets o"}, unchecked: "c sets o"},
		"bound off, on":              {want: toolConfig{Entries: off}, got: toolConfig{Entries: on}, finding: "binds it off"},
		"project not read":           {boundOn: true, want: toolConfig{Entries: on}, got: toolConfig{Uncompared: "no config"}, unchecked: "no config"},
		"release not read":           {boundOn: true, want: toolConfig{Uncompared: "no preset"}, got: toolConfig{Entries: on}, unchecked: "no preset"},
	} {
		findings, unchecked, _ := heldFindings("lint", "lint.yml", bound(c.boundOn), c.want, c.got, noWaiver)
		if (c.finding == "") != (len(findings) == 0) || c.finding != "" && !strings.Contains(findings[0].Missing, c.finding) ||
			(c.unchecked == "") != (len(unchecked) == 0) || c.unchecked != "" && !strings.Contains(unchecked[0], c.unchecked) {
			t.Errorf("%s: got %+v and %v", name, findings, unchecked)
		}
	}
	// neither side read: what stopped the project's is not hidden behind the release's
	_, both, _ := heldFindings("lint", "lint.yml", bound(true), toolConfig{Uncompared: "no preset"}, toolConfig{Uncompared: "no config"}, noWaiver)
	if !slices.Equal(both, []string{"no preset", "no config"}) {
		t.Errorf("neither side read: %v", both)
	}
}

// TestAPluginThatDoesNotOpenIsALinePerTool: the check goes on. Risk: one
// unapproved plugin ends the whole check, or its tool's rules go unsaid.
func TestAPluginThatDoesNotOpenIsALinePerTool(t *testing.T) {
	t.Parallel()
	by := pluginTools{show: func(s string) string { return s }}
	rows := []audit.Source{{Tool: "read"}}
	bs := []audit.Binding{{Tool: "lint", Key: "a"}, {Tool: "lint", Key: "b"}, {Tool: "read", Key: "c"}}
	configs, said, lines := by.add(context.Background(), nil, AuditPlugins{Root: "/proj", Plugins: unlisted{}}, nil, bs, rows)
	if len(configs) != 1 || len(said) != 1 || len(lines) != 1 || lines[0].Tool != "lint" || lines[0].Bindings != 2 || !strings.HasSuffix(lines[0].Msg, "run: gragas plugin approve lint@1.0.0") {
		t.Errorf("got %+v, %+v, %+v", configs, said, lines)
	}
}

// unlisted is a port.Plugins with one plugin that nobody approved, so nothing
// is loaded.
type unlisted struct{ port.Plugins }

func (unlisted) List(context.Context, string) ([]model.PluginRef, error) {
	return []model.PluginRef{{Name: "lint", Version: "1.0.0"}}, nil
}

func (unlisted) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return nil, port.ErrNotApproved
}

// TestEachBoundToolIsReadOneWayOrSaid: by its row or its plugin, never both
// and never neither without a line. Risk: a tool's rules are judged by nobody
// and nothing says so.
func TestEachBoundToolIsReadOneWayOrSaid(t *testing.T) {
	t.Parallel()
	by := pluginTools{manifests: map[string]plugin.Tool{"plugged": {}, "both": {}}}
	out, both := by.sources([]audit.Source{{Tool: "row", Kind: audit.KindEntries}, {Tool: "both", Kind: audit.KindEntries}})
	if !slices.Equal(both, []string{"both"}) {
		t.Fatalf("both = %q", both)
	}
	bs := []audit.Binding{{Tool: "row"}, {Tool: "plugged"}, {Tool: "both"}, {Tool: "none"}}
	said := unjudgedTools(bs, append(out, audit.Source{Tool: "both"}), "no reader")
	if len(out) != 2 || out[0].Tool != "row" || out[1].Tool != "plugged" || len(said) != 1 || said[0].Tool != "none" {
		t.Errorf("sources = %+v, said = %+v", out, said)
	}
}

func noWaiver(string, string) (string, bool) { return "", false }

// TestAWaivedRulesOptionsAreNotAsked: two rules share an entry and one is
// waived. Risk: the waiver does nothing for its own rule, or it hides the
// other rule's option.
func TestAWaivedRulesOptionsAreNotAsked(t *testing.T) {
	t.Parallel()
	option := func(name string) map[string]any { return map[string]any{"rules": map[string]any{name: true}} }
	entry := func(names ...string) toolConfig {
		set := canon.Object{}
		for _, n := range names {
			set[n] = canon.Bool(true)
		}
		return toolConfig{Entries: []plugin.Entry{{Key: "depguard", On: true, Options: canon.Object{"rules": set}}}}
	}
	bound := []boundEntry{{Tool: "golangci-lint", Key: "depguard", On: true, membersAdd: []string{"rules"}, Rules: []model.RuleID{"a.b.1", "a.b.2"},
		options: []ruleOptions{{"a.b.1", option("one")}, {"a.b.2", option("two")}}}}
	second := func(rule, _ string) (string, bool) { return "2030-01-01", rule == "a.b.2" }
	for name, c := range map[string]struct {
		got      toolConfig
		findings int
	}{
		"the waived option gone": {got: entry("one")},
		"the waived option kept": {got: entry("one", "two")},
		"the other's gone":       {got: entry("two"), findings: 2},
	} {
		findings, unchecked, _ := heldFindings("golangci-lint", "lint.yml", bound, entry("one", "two"), c.got, second)
		if len(findings) != c.findings || len(unchecked) > 0 {
			t.Errorf("%s: got %+v, %q", name, findings, unchecked)
		}
	}
}

// TestATscShapedToolIsHeldAgainstItsManifestsPreset: a tool that places no
// file, as tsc, is compared with the release's file of its manifest's preset
// path. The project's config may extend and say more of its own; a bound entry
// that is weaker is a finding, and a release without the file checks nothing.
// Risk: a tool that extends is never judged, or is said to be held unread.
func TestATscShapedToolIsHeldAgainstItsManifestsPreset(t *testing.T) {
	t.Parallel()
	manifest := plugin.Tool{Tool: "tsc", Extends: true, Build: &plugin.ManifestBuild{Names: []string{"tsconfig.json"}},
		Config: &plugin.ToolConfig{Files: []string{"tsconfig.json"}}}
	bound := boundIn(model.Book{Rules: []model.Rule{{ID: "ts.a.1", Status: model.Active,
		Bindings: []model.Binding{{Tool: "tsc", Target: model.TargetType("source"), Key: "strict", Severity: "error"}}}}},
		func(model.Rule, model.Binding) bool { return true })
	shipped := map[string][]byte{"tsconfig.json": []byte("strict")}
	for name, c := range map[string]struct {
		config   string
		presets  map[string][]byte
		found    int
		said     string
		unlisted string
	}{
		"held, with more of its own": {config: "strict module", presets: shipped},
		"the bound flag gone":        {config: "module", presets: shipped, found: 1},
		"no preset in the release":   {config: "strict", said: "no preset tsconfig.json"},
		"a preset not read":          {config: "strict", unlisted: "the release lists no such file", said: "lists no such file"},
	} {
		w := porttest.NewWorld(t)
		r := toolReader{tree: w.Ports().Tree, l: project.Loaded{Root: w.Seed("/proj", map[string]string{"tsconfig.json": c.config}), PinPath: ".gragas/pin.json"},
			manifest: manifest, entries: lineEntries, unlisted: map[string]string{"tsconfig.json": c.unlisted}}
		want, err := r.expected(t.Context(), plugin.TargetSource, c.presets)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := r.observe(t.Context(), "", plugin.TargetSource)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		findings, unchecked, _ := heldFindings("tsc", "tsconfig.json", bound, want, got, noWaiver)
		said := strings.Join(unchecked, "; ")
		if len(findings) != c.found || (c.said == "") != (said == "") || !strings.Contains(said, c.said) {
			t.Errorf("%s: findings %+v, not checked %q", name, findings, said)
		}
	}
}

// TestAManifestsConfigIsAFileOrAnError: what explain reads of a tool its
// plugin names the config of. A manifest with no config block names none, and
// one with a placed file alone has that file read. Risk: a tool's defaults are
// shown as the project's config.
func TestAManifestsConfigIsAFileOrAnError(t *testing.T) {
	t.Parallel()
	placed := plugin.Tool{Tool: "lint", Setting: &plugin.Setting{Argv: &plugin.SettingArgv{File: "set.yml"}}}
	for name, c := range map[string]struct {
		manifest  plugin.Tool
		file, why string
	}{
		"no config block":        {manifest: plugin.Tool{Tool: "lint"}, why: "names no config file"},
		"a placed file alone":    {manifest: placed, file: ".gragas/presets/lint/set.yml"},
		"the placed file absent": {manifest: plugin.Tool{Tool: "other", Setting: placed.Setting}, why: "there is no .gragas/presets/other/set.yml"},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("/proj", map[string]string{".gragas/presets/lint/set.yml": "placed"})
		got, err := manifestConfig(toolReader{tree: w.Ports().Tree, l: project.Loaded{Root: root, PinPath: ".gragas/pin.json"}, manifest: c.manifest}, "")
		said, files := "", []string{}
		if err != nil {
			said = err.Error()
		}
		for _, f := range got {
			files = append(files, f.Path)
		}
		if strings.Join(files, " ") != c.file || (c.why == "") != (said == "") || !strings.Contains(said, c.why) {
			t.Errorf("%s: files %q, error %q", name, files, said)
		}
	}
}

// TestAPlacedFileAloneNeedsEntriesToBeJudged: go has a row that says there is
// no config, and its plugin places a file of flags. Risk: the plugin and the
// row both name go, and its rules are not checked at all.
func TestAPlacedFileAloneNeedsEntriesToBeJudged(t *testing.T) {
	t.Parallel()
	flags := &plugin.Setting{Argv: &plugin.SettingArgv{File: "go-analyzers.json"}}
	entries := []plugin.Op{plugin.OpPlan, plugin.OpEntries}
	for name, c := range map[string]struct {
		manifest plugin.Tool
		read     bool
	}{
		"go, a file and no entries": {manifest: plugin.Tool{Tool: "go", Setting: flags, Provides: []plugin.Op{plugin.OpPlan, plugin.OpBuild}}},
		"a file and entries":        {manifest: plugin.Tool{Tool: "lint", Setting: flags, Provides: entries}, read: true},
		"a config block":            {manifest: plugin.Tool{Tool: "lint", Config: &plugin.ToolConfig{Files: []string{"lint.yml"}}}, read: true},
		"neither":                   {manifest: plugin.Tool{Tool: "lint", Provides: entries}},
	} {
		if got := readByPlugin(c.manifest); got != c.read {
			t.Errorf("%s: read by its plugin %v, want %v", name, got, c.read)
		}
	}
}

// TestARowThatReadsTheProjectAgreesWithAManifestThatSaysSo: a row and a
// manifest of one tool stand as the row where both say the project is read and
// name the same config. A row of the config alone gives way to a manifest that
// names its config, and the plugin is still to be asked. The rest are a clash.
// Planted: every pair a clash (the agreeing row red); the row of the config
// alone stays beside a manifest with config.project.
func TestARowThatReadsTheProjectAgreesWithAManifestThatSaysSo(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	for name, c := range map[string]struct {
		row      bool
		manifest *plugin.ToolConfig
		agree    bool
		givesWay bool
	}{
		"the pair":                  {row: true, manifest: &plugin.ToolConfig{Files: []string{"a.toml"}, Project: &yes}, agree: true},
		"other files":               {row: true, manifest: &plugin.ToolConfig{Files: []string{"b.toml"}, Project: &yes}},
		"no member":                 {row: true, manifest: &plugin.ToolConfig{Files: []string{"a.toml"}}},
		"a member that says no":     {row: true, manifest: &plugin.ToolConfig{Files: []string{"a.toml"}, Project: &no}},
		"a row of the config alone": {manifest: &plugin.ToolConfig{Files: []string{"a.toml"}, Project: &yes}, givesWay: true},
		"a manifest with no config": {row: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			by := pluginTools{manifests: map[string]plugin.Tool{"t": {Config: c.manifest}}}
			out, both := by.sources([]audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"a.toml"}, Project: c.row}})
			// a row that gives way leaves its manifest for the plugin's source
			stands, left := c.agree || c.givesWay, 0
			if c.givesWay {
				left = 1
			}
			if stands != (len(both) == 0) || stands != (len(out) == 1) || len(by.manifests) != left || c.givesWay && len(out) == 1 && out[0].Project {
				t.Errorf("sources = %+v, both = %q, manifests left %d", out, both, len(by.manifests))
			}
		})
	}
}
