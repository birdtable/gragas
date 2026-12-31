package coreapi_test

import (
	"errors"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// evalRule is one rule bound to the ast-grep rule no-eval, with its body.
func evalRule() model.Rule { return astRule("go.errors.1", "no-eval", "eval($A)") }

func execRule() model.Rule { return astRule("go.errors.2", "no-exec", "exec($A)") }

// astRule is one rule bound to the ast-grep rule of key, matching pattern.
func astRule(id, key, pattern string) model.Rule {
	r := rule(id, "active", "ast-grep", key)
	b := &r.Bindings[0]
	b.Target, b.Severity = "source", "warning"
	b.Value, b.Options = map[string]any{"pattern": pattern}, map[string]any{"language": "JavaScript"}
	return r
}

const (
	sgconfig = "ruleDirs: [rules]\n"
	asSet    = "id: no-eval\nlanguage: JavaScript\nseverity: warning\nrule: {pattern: eval($A)}\n"
)

// ruleEntries answers the entries of the rule file it is given as the plugin
// does: one to a document, the body its value, off when its severity is. A
// document that is no mapping is refused.
func ruleEntries(r plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	out := plugin.EntriesResponse{Entries: []plugin.Entry{}}
	for _, c := range r.Config {
		if c.Path != "rules.yml" {
			return out, errors.New("the config file " + c.Path + " is not rules.yml")
		}
		for doc := range strings.SplitSeq(*c.Data.Text, "---\n") {
			if strings.TrimSpace(doc) == "" {
				continue
			}
			e := plugin.Entry{Options: canon.Object{}, On: true}
			for line := range strings.SplitSeq(strings.TrimSpace(doc), "\n") {
				k, v, ok := strings.Cut(line, ": ")
				if !ok {
					return out, errors.New("it is not YAML")
				}
				switch k {
				case "id":
					e.Key = v
				case "severity":
					s := plugin.Severity(v)
					e.Severity, e.On = &s, v != "off"
				case "rule":
					name, arg, _ := strings.Cut(strings.Trim(v, "{}"), ": ")
					e.Value = canon.Object{name: canon.String(arg)}
				default:
					e.Options.(canon.Object)[k] = canon.String(v)
				}
			}
			out.Entries = append(out.Entries, e)
		}
	}
	return out, nil
}

// tickingClock is a second later each time it is asked: a read run is named by
// the instant it begins, and each rule file is read in a run of its own.
type tickingClock struct{ n atomic.Int64 }

func (c *tickingClock) Now() time.Time {
	return time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC).Add(time.Duration(c.n.Add(1)) * time.Second)
}

// astGrepCheck is the check of a project of files, with the readers gragas
// ships and a stand-in plugin of ast-grep installed.
func astGrepCheck(t *testing.T, files map[string]string) model.ProjectCheck {
	t.Helper()
	return astGrepCheckOf(t, goRules(evalRule()), files)
}

// pinAstGrepRelease pins l to a release that binds go.errors.1 to ast-grep's
// no-eval with the body given and holds that rule as the tool's preset: a
// preset is read only from a release.
func pinAstGrepRelease(t *testing.T, w projWorld, l *project.Loaded, a *coreapi.ProjectAsk, body string, two bool) {
	t.Helper()
	doc := releasedBook(t)
	parentless(&doc)
	rule := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
	if rule < 0 || len(doc.Rules[rule].Bindings) == 0 {
		t.Fatal("the fixture book binds nothing of go.errors.1")
	}
	b := doc.Rules[rule].Bindings[0]
	b.Tool, b.Key, b.Rung, b.Severity = "ast-grep", "no-eval", 0, "warning"
	b.Target = "source"
	b.Value = map[string]any{"pattern": "eval($A)"}
	if body == "helper" {
		b.Value = map[string]any{"matches": body}
	}
	b.Options = map[string]any{"language": "JavaScript"}
	for i := range doc.Rules {
		// no rule here turns on a kind: the pin names none
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
	}
	if two {
		// a warning holds no must rule, and the second rule is one no config holds
		b.Severity = "error"
	}
	doc.Rules[rule].Bindings, doc.Rules[rule].Scope = []model.Binding{b}, nil
	if two {
		second, other := doc.Rules[rule], b
		other.Key, other.Value = "no-exec", map[string]any{"pattern": "exec($A)"}
		if body == "off" {
			other.Severity = "off"
		}
		second.ID, second.Bindings = "go.errors.2", []model.Binding{other}
		doc.Rules = []model.Rule{doc.Rules[rule], second}
	}
	if body == "shared" {
		shareKey(&doc, rule)
	}
	preset := asSet
	if body == "helper" {
		preset = strings.Replace(asSet, "{pattern: eval($A)}", "{matches: helper}", 1)
	}
	if two {
		second := strings.NewReplacer("no-eval", "no-exec", "eval(", "exec(").Replace(asSet)
		if body == "off" {
			second = strings.Replace(second, "warning", "off", 1)
		}
		preset += "---\n" + second
	}
	if body == "shared" {
		preset = releaseRules
	}
	pinAstGrepBook(t, w, l, a, doc, preset)
}

// pinAstGrepBook pins l to a release of doc that holds preset as ast-grep's.
func pinAstGrepBook(t *testing.T, w projWorld, l *project.Loaded, a *coreapi.ProjectAsk, doc model.Book, preset string) {
	t.Helper()
	tag := map[string]string{format.RulebookFile: releaseJSON(bookText(t, doc)), "presets/ast-grep/rules.yml": preset}
	hash := porttest.TreeSum(tag)
	readStandIns(w.World)
	w.SeedSchemas("v3/identity.schema.json")
	assets := map[string]string{}
	for name, content := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", name)] = content
	}
	w.SeedAssets(assets)
	w.Seed(releasesCache, nil)
	w.SeedRelease(parentSource, parentTag, tag)
	got, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
		release.Want{Source: parentSource, Version: "0.9.0", ContentHash: hash}, nil)
	if err != nil {
		t.Fatalf("Fetch the release: %v", err)
	}
	l.Rulebook = got.Root
	l.Pin.Source, l.Pin.Version = parentSource, "0.9.0"
	l.Records.Lock = &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: l.Pin.Rulebook, Version: "0.9.0", Fingerprint: hash}}}
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
}

// astGrepCheckOf is astGrepCheck with the go rules given.
func astGrepCheckOf(t *testing.T, rules []model.Rule, files map[string]string, links ...[2]string) model.ProjectCheck {
	t.Helper()
	return astGrepCheckReading(t, ruleEntries, rules, files, links...)
}

// astGrepCheckReading is astGrepCheckOf with the plugin's entries call given.
func astGrepCheckReading(t *testing.T, entries func(plugin.EntriesRequest) (plugin.EntriesResponse, error), rules []model.Rule,
	files map[string]string, links ...[2]string) model.ProjectCheck {
	t.Helper()
	return astGrepCheckWith(t, func(p *porttest.StandinPlugin) { p.OnEntries = entries }, rules, files, links...)
}

// astGrepCheckWith is astGrepCheckOf with the stand-in plugin made up by set.
func astGrepCheckWith(t *testing.T, set func(*porttest.StandinPlugin), rules []model.Rule,
	files map[string]string, links ...[2]string) model.ProjectCheck {
	t.Helper()
	return astGrepCheckPinned(t, set, nil, rules, files, links...)
}

// astGrepCheckPinned is astGrepCheckWith with the release pinned by pin, nil for
// the one the rules ask for.
func astGrepCheckPinned(t *testing.T, set func(*porttest.StandinPlugin), pin func(projWorld, *project.Loaded, *coreapi.ProjectAsk), rules []model.Rule,
	files map[string]string, links ...[2]string) model.ProjectCheck {
	t.Helper()
	const tool = "ast-grep"
	w, l := projectOf(t, rules, files, "go")
	l.Root = w.Seed("/proj", files)
	for _, ln := range links {
		w.Link(l.Root, ln[0], ln[1])
	}
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = tool
	utils := "utilDirs"
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"sgconfig.yml", "sgconfig.yaml"}, Beside: []string{}, RuleFiles: &plugin.ConfigRules{
		Dirs: "ruleDirs", Utils: &utils, Ext: []string{".yml", ".yaml"}, As: "rules.yml", Unsure: []string{"languageGlobs", "customLanguages", "languageInjections"},
	}}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = ruleEntries
	p.Facts.Place = []string{"rules.yml"}
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"rules.yml"}}
	set(p)
	w.PluginsOf().Install(string(l.Root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
	ports := w.Ports()
	a := asked()
	a.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	if _, ok := files["pkg/.gragas/manifest.json"]; ok {
		a.Files.Manifest = ".gragas/manifest.json"
	}
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: &scriptedSandbox{level: model.Isolated},
		FileJournal: ports.FileJournal, Clock: &tickingClock{}, Root: l.Root, Command: "check", Engine: "v0.0.0-test"}
	body := "pattern"
	if slices.ContainsFunc(rules, func(r model.Rule) bool { v, _ := r.Bindings[0].Value.(map[string]any); return v["matches"] == "helper" }) {
		body = "helper"
	}
	if p.Facts.Needs != nil {
		body = "off"
	}
	if slices.ContainsFunc(rules, func(r model.Rule) bool { return r.ID == "go.errors.3" }) {
		body = "shared"
	}
	if pin == nil {
		pin = func(w projWorld, l *project.Loaded, a *coreapi.ProjectAsk) {
			pinAstGrepRelease(t, w, l, a, body, slices.ContainsFunc(rules, func(r model.Rule) bool { return r.ID == "go.errors.2" }))
		}
	}
	pin(w, &l, &a)
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// astGrepSays is the findings and the not checked rows of ast-grep, a line
// each.
func astGrepSays(got model.ProjectCheck) (findings, rows []string) {
	for _, f := range ofKind(got, model.GateToolConfig) {
		findings = append(findings, f.File+": "+f.Msg)
	}
	for _, n := range got.NotChecked {
		if n.Tool == "ast-grep" {
			rows = append(rows, n.Msg)
		}
	}
	return findings, rows
}

// TestCheckProjectReadsAstGrepsRuleFiles: a rule is held by a rule file below
// a folder of ruleDirs that is the rulebook's or stricter, and nothing the tool
// does not read counts.
// Risk: a project that keeps a rule's id over another pattern, hides its file
// or narrows it passes.
func TestCheckProjectReadsAstGrepsRuleFiles(t *testing.T) {
	t.Parallel()
	const absent = "sgconfig.yml: go.errors.1 (ast-grep no-eval): no-eval is not set"
	const differs = "rules/a.yml: go.errors.1 (ast-grep no-eval): no-eval differs from the rulebook's rule: "
	for name, c := range map[string]struct {
		files   map[string]string
		finding string
		row     string
		link    [2]string
	}{
		"as the rulebook's":        {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet}},
		"stricter, deeper":         {files: map[string]string{"sgconfig.yaml": sgconfig, "rules/sub/a.yaml": strings.Replace(asSet, "warning", "error", 1)}},
		"no config":                {files: map[string]string{"rules/a.yml": asSet}, finding: "sgconfig.yml: go.errors.1 (ast-grep): there is no sgconfig.yml: check looks for sgconfig.yml or sgconfig.yaml at the root of the repository, so 1 rule is not held: go.errors.1 (no-eval)"},
		"no such rule":             {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": strings.Replace(asSet, "no-eval", "other", 1)}, finding: absent},
		"not an ending":            {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.YML": asSet, "rules/b.txt": asSet}, finding: absent},
		"a hidden file":            {files: map[string]string{"sgconfig.yml": sgconfig, "rules/.a.yml": asSet}},
		"a hidden folder":          {files: map[string]string{"sgconfig.yml": sgconfig, "rules/.d/a.yml": asSet}, finding: absent},
		"up past a name":           {files: map[string]string{"sgconfig.yml": "ruleDirs: [link/../rules]\n", "rules/a.yml": asSet, "deep/in/x.txt": ""}, link: [2]string{"link", "deep/in"}, row: "the folder link/../rules was not read: it has .. after a name"},
		"an ignore in capitals":    {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/.IGNORE": "a.yml\n"}, row: "the folder rules was not read: it holds .IGNORE"},
		"a git ignore in capitals": {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/.GITIGNORE": "a.yml\n"}, row: "the folder rules was not read: it holds .GITIGNORE"},
		"too many folders":         {files: map[string]string{"sgconfig.yml": "ruleDirs: [" + strings.Repeat("rules, ", 1001) + "rules]\n", "rules/x.txt": ""}, row: "sgconfig.yml names more than 2000 folders to look at"},
		"a file too large":         {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet + "# " + strings.Repeat("a", 1<<20) + "\n"}, row: "rules/a.yml was not read: it is larger than 1 MiB"},
		"off":                      {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": strings.Replace(asSet, "warning", "off", 1)}, finding: "rules/a.yml: go.errors.1 (ast-grep no-eval): no-eval is off"},
		"a lower severity":         {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": strings.Replace(asSet, "warning", "hint", 1)}, finding: "severity"},
		"another pattern":          {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": strings.Replace(asSet, "eval($A)", "zzz", 1)}, finding: differs + "the value"},
		"narrowed":                 {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet + "ignores: src\n"}, finding: differs + "the options"},
		"a second file broken":     {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/b.yml": "x\n"}, row: "ast-grep: rules/b.yml was not read: "},
		"a link beside the rule":   {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "deep/b.yml": asSet}, link: [2]string{"rules/l", "deep"}, row: "ast-grep: rules/l"},
		"an ignore beside":         {files: map[string]string{"sgconfig.yml": "ruleDirs: [rules, more]\n", "rules/a.yml": asSet, "more/.gitignore": "x\n"}, row: "ast-grep: the folder more was not read: it holds .gitignore"},
		"a folder outside beside":  {files: map[string]string{"sgconfig.yml": "ruleDirs: [rules, ../x]\n", "rules/a.yml": asSet}, row: "ast-grep: the folder ../x was not read: it is not a folder inside the project"},
		"a broken file alone":      {files: map[string]string{"sgconfig.yml": sgconfig, "rules/b.yml": "x\n"}, row: "ast-grep rules were not checked: go.errors.1: no-eval: it is in no file that was read, and rules/b.yml was not read: "},
		"used twice":               {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/b.yml": asSet}, finding: "rules/b.yml: go.errors.1 (ast-grep no-eval): no-eval differs from the rulebook's rule: the config holds the entry 2 times, so no one of them is the one that runs: it is in rules/a.yml and rules/b.yml"},
		"an ignore file":           {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/.gitignore": "a.yml\n"}, row: "the folder rules was not read: it holds .gitignore"},
		"a folder outside":         {files: map[string]string{"sgconfig.yml": "ruleDirs: [../x]\n"}, row: "the folder ../x was not read: it is not a folder inside the project"},
		"a folder not there":       {files: map[string]string{"sgconfig.yml": sgconfig}, row: "there is no folder rules"},
		"globs, held":              {files: map[string]string{"sgconfig.yml": sgconfig + "languageGlobs: {html: ['*.js']}\n", "rules/a.yml": asSet}, row: "sgconfig.yml sets languageGlobs"},
		"globs, weaker":            {files: map[string]string{"sgconfig.yml": sgconfig + "languageGlobs: {html: ['*.js']}\n", "rules/a.yml": strings.Replace(asSet, "warning", "off", 1)}, finding: "no-eval is off"},
		"custom languages":         {files: map[string]string{"sgconfig.yml": sgconfig + "customLanguages: {}\n", "rules/a.yml": asSet}, row: "sgconfig.yml sets customLanguages"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var links [][2]string
			if c.link[0] != "" {
				links = append(links, c.link)
			}
			got := astGrepCheckOf(t, goRules(evalRule()), c.files, links...)
			// an absent rule beside an unread file is left unchecked, which
			// ends the run not ready
			if name == "a broken file alone" && !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return n.Tool == "ast-grep" && n.Left == nil && n.Bindings > 0 && strings.Contains(n.Msg, c.row)
			}) {
				t.Errorf("no row of a binding left unchecked: %+v", got.NotChecked)
			}
			if name == "a broken file alone" && got.Word() != model.NotReady {
				t.Errorf("ends %s, want not ready", got.Word())
			}
			// the rule is held by the file read, and the unread part still ends
			// the run not ready
			if (strings.Contains(name, "beside") || name == "a second file broken") && got.Word() != model.NotReady {
				t.Errorf("ends %s, want not ready", got.Word())
			}
			findings, rows := astGrepSays(got)
			for what, want := range map[string]struct {
				got  []string
				part string
			}{"findings": {findings, c.finding}, "rows": {rows, c.row}} {
				all := strings.Join(want.got, "\n")
				if want.part == "" && all != "" || want.part != "" && !strings.Contains(all, want.part) {
					t.Errorf("%s:\n%s\nwant %q", what, all, want.part)
				}
			}
		})
	}
}

// TestCheckProjectReadsTheRuleFilesAboveAPackage: a package's own project
// config may name a folder of the repository above the package.
// Risk: a package that shares the root's rules is told it has none.
func TestCheckProjectReadsTheRuleFilesAboveAPackage(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ rule, finding, fix string }{
		"held":   {rule: asSet},
		"weaker": {rule: strings.Replace(asSet, "warning", "off", 1), finding: "rules/a.yml: go.errors.1 (ast-grep no-eval): no-eval is off", fix: "in a rule file of a folder ruleDirs"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := astGrepCheck(t, map[string]string{
				"pkg/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
				"sgconfig.yml":              sgconfig, "pkg/sgconfig.yml": "ruleDirs: [../rules, own]\n", "rules/a.yml": c.rule,
				"pkg/own/b.yml": "id: other\n",
			})
			findings, rows := astGrepSays(got)
			all := strings.Join(findings, "\n")
			// Both configs name the one folder, and its rule is said once.
			if c.finding != all && (c.finding == "" || !strings.HasPrefix(all, c.finding) || len(findings) != 1) {
				t.Errorf("findings:\n%s\nwant %q", all, c.finding)
			}
			if len(rows) != 0 {
				t.Errorf("rows = %q, want none", rows)
			}
			for _, f := range ofKind(got, model.GateToolConfig) {
				if !strings.Contains(f.Fix, c.fix) {
					t.Errorf("fix = %q, want %q", f.Fix, c.fix)
				}
			}
		})
	}
}

// TestCheckProjectSaysARuleThatRefersToAUtilityIsNotChecked: a rule as the
// rulebook's whose matches names a utility of utilDirs is not said to be held.
// Risk: the utility is weakened and the rule passes.
func TestCheckProjectSaysARuleThatRefersToAUtilityIsNotChecked(t *testing.T) {
	t.Parallel()
	matching := evalRule()
	matching.Bindings[0].Value = map[string]any{"matches": "helper"}
	book := goRules(matching)
	rule := strings.Replace(asSet, "{pattern: eval($A)}", "{matches: helper}", 1)
	for name, c := range map[string]struct{ config, row string }{
		"with utilDirs":    {sgconfig + "utilDirs: [utils]\n", "no-eval refers to helper, which sgconfig.yml may define in utilDirs"},
		"without utilDirs": {sgconfig, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			findings, rows := astGrepSays(astGrepCheckOf(t, book, map[string]string{"sgconfig.yml": c.config, "rules/a.yml": rule}))
			all := strings.Join(rows, "\n")
			if c.row == "" && all != "" || !strings.Contains(all, c.row) || len(findings) != 0 {
				t.Errorf("findings = %q, rows:\n%s\nwant %q", findings, all, c.row)
			}
		})
	}
}
