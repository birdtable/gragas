package coreapi_test

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// evalRule is one rule bound to the ast-grep rule no-eval, with its body.
const evalRule = `  - id: go.errors.1
    statement: Hold no-eval.
    strength: must
    status: active
    origin: authored
    sources:
      - {ref: effective-go, backs: rule}
    bindings:
      - {tool: ast-grep, target: source, key: no-eval, value: {pattern: eval($A)}, options: {language: JavaScript}, severity: warning, rung: 0, run_point: push}
`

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
	return astGrepCheckOf(t, goRules(evalRule), files)
}

// astGrepCheckOf is astGrepCheck with the go rules of goFile.
func astGrepCheckOf(t *testing.T, goFile string, files map[string]string, links ...[2]string) model.ProjectCheck {
	t.Helper()
	const tool = "ast-grep"
	w, l := projectOf(t, goFile, files, "go")
	l.Root = w.Seed("/proj", files)
	for _, ln := range links {
		w.Link(l.Root, ln[0], ln[1])
	}
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = tool
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = ruleEntries
	w.PluginsOf().Install(string(l.Root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
	ports := w.Ports()
	a := asked()
	a.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	if _, ok := files["pkg/.gragas/manifest.json"]; ok {
		a.Files.Manifest = ".gragas/manifest.json"
	}
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: &scriptedSandbox{level: model.Isolated},
		FileJournal: ports.FileJournal, Clock: &tickingClock{}, Root: l.Root, Command: "check", Engine: "v0.0.0-test"}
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
	const absent = "sgconfig.yml: go.errors.1 (ast-grep no-eval): no rule file has the id no-eval"
	const differs = "rules/a.yml: go.errors.1 (ast-grep no-eval): no-eval differs from the rulebook's rule: "
	for name, c := range map[string]struct {
		files   map[string]string
		finding string
		row     string
		link    [2]string
	}{
		"as the rulebook's":        {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet}},
		"stricter, deeper":         {files: map[string]string{"sgconfig.yaml": sgconfig, "rules/sub/a.yaml": strings.Replace(asSet, "warning", "error", 1)}},
		"no config":                {files: map[string]string{"rules/a.yml": asSet}, finding: "sgconfig.yml: go.errors.1 (ast-grep no-eval): there is no sgconfig.yml"},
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
		"a broken file alone":      {files: map[string]string{"sgconfig.yml": sgconfig, "rules/b.yml": "x\n"}, row: "ast-grep: go.errors.1 was not checked: no-eval was not found, and not every rule file was read"},
		"used twice":               {files: map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/b.yml": asSet}, row: "no-eval is in rules/a.yml and rules/b.yml"},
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
			findings, rows := astGrepSays(astGrepCheckOf(t, goRules(evalRule), c.files, links...))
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
	book := goRules(strings.Replace(evalRule, "{pattern: eval($A)}", "{matches: helper}", 1))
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
