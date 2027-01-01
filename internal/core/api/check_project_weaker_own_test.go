package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ownConfigName is the config of the project's own that extends the placed file.
const ownConfigName = "standin.yml"

// offRecord is a record of the value of go.errors.9 in file, which is code.
func offRecord(file, value string) string {
	return `{"everywhere":true,"file":"` + file + `","format":1,"kind":"weaker-value","rule":"go.errors.9","theirs":"\"` + value + `\"","tool":"standin"}` + "\n"
}

// offNamed is the weaker value a comparison names of go.errors.9 in the
// project's config, which is code and so has no line.
func offNamed(theirs canon.Value) plugin.CompareLine {
	yes := true
	return plugin.CompareLine{File: ownConfigName, Rule: "go.errors.9",
		Verdict: plugin.VerdictWeaker, Looser: &yes, Theirs: theirs, Folders: []string{}}
}

// numbered is "a off" at the first line of the project's config, holding in
// folders, with a record of it in each, or of everywhere where none is named.
func numbered(folders ...string) (plugin.CompareLine, string) {
	line := offNamed(canon.String("off"))
	line.Line, line.EndLine, line.Folders = 1, 1, folders
	var rows string
	if len(folders) == 0 {
		rows = `{"everywhere":true,"file":"` + ownConfigName + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"a off","theirs":"\"off\"","tool":"standin"}` + "\n"
	}
	for _, folder := range folders {
		rows += `{"file":"` + ownConfigName + `","folder":"` + folder + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"a off","theirs":"\"off\"","tool":"standin"}` + "\n"
	}
	return line, rows
}

// ownOffCase is a project whose config switches go.errors.9 off, with what
// its record holds and what the plugin answers.
type ownOffCase struct {
	config string // the project's config, "" for "a off"
	record string // the record's lines, "" for the one of that config
	lines  []plugin.CompareLine
	got    plugin.CompareResponse // the rest of the comparison
	unseen bool
	twoKey bool   // the rule is bound to a second key, which holds
	have   string // the placed file, "" for the one that is right
	linked bool   // a second config is a link, which is not followed
}

// listed is the check of c: whether its finding that the entry is off is listed
// only, and what fails.
func (c ownOffCase) listed(t *testing.T, failOn []model.GateKind) (listed bool, failing []string, rows []model.NotChecked) {
	t.Helper()
	config := c.config
	if config == "" {
		config = "a off\n"
	}
	record := c.record
	if record == "" {
		record = offRecord(ownConfigName, "off")
	}
	lines := c.lines
	if lines == nil {
		lines = []plugin.CompareLine{offNamed(canon.String("off"))}
	}
	answer := c.got
	answer.Lines = lines
	if c.unseen {
		answer.Unseen = []plugin.Unread{{File: ownConfigName, Why: "a part from a package"}}
	}
	bundle := boundStandin(t)
	if c.twoKey {
		bundle = func(book string) string {
			const end = `"run_point": "commit"}]},`
			return strings.Replace(boundStandin(t)(book), end, `"run_point": "commit"}, {"tool": "standin", "target": "source", "key": "b", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
		}
	}
	declared := ownConfig()
	if c.linked {
		declared[1] = strings.Replace(declared[1], `"standin.yml"`, `"standin.yml", "standin.other.yml"`, 1)
	}
	files := map[string]string{weakerFile: standinRow + record, ownConfigName: config}
	var links map[string]string
	names := []string{ownConfigName}
	if c.linked {
		names = append(names, "standin.other.yml")
		links = map[string]string{"standin.other.yml": "gone"}
	}
	got, _, err := placedProject{have: c.have, files: files, links: links, bundle: bundle,
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			// as ESLint is: the project's config extends the placed file
			p := reads(w, root)
			p.Facts.Extends, p.Facts.Build.Own = true, nil
			p.Facts.Config = &plugin.ToolConfig{Files: names, Beside: []string{"package.json"}}
			p.Facts.Setting = &plugin.Setting{At: &plugin.SettingAt{File: "standin.conf", At: "/extends", Form: plugin.WiringFormList}}
			p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCompareUnseen)
			p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) { return answer, nil }
			w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
			return p
		},
		manifest: append(declared, `"extends": false, "place": ["standin.conf"], "setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}`,
			`"extends": true, "place": ["standin.conf"], "setting": {"file": "standin.conf", "at": "/extends", "form": "list"}`, `, "own": "project.json"`, ``),
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			readsScratch(p, a)
			a.FailOn = failOn
		}}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if f.Fails() {
			failing = append(failing, f.Msg)
		}
	}
	at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool {
		return f.Rule == "go.errors.9" && f.File == ownConfigName && strings.HasPrefix(f.Msg, "go.errors.9 (standin a): ")
	})
	if at < 0 {
		t.Fatalf("no finding of the entry: %+v rows %+v", got.Findings, got.NotChecked)
	}
	return !got.Findings[at].Fails(), failing, got.NotChecked
}

// TestARecordedOffInTheProjectsOwnConfigFailsNothing: a rule the project's own
// config switches off and its record holds is listed and fails nothing, with
// nothing unseen and beside a part the plugin could not see, whose row stays.
// Risk: a project that did what it was told has no way to a green check.
func TestARecordedOffInTheProjectsOwnConfigFailsNothing(t *testing.T) {
	t.Parallel()
	object := canon.Object{"severity": canon.String("off"), "options": canon.Object{}}
	ofObject := strings.Replace(offRecord(ownConfigName, "off"), `"theirs":"\"off\""`, `"theirs":"{\"options\":{},\"severity\":\"off\"}"`, 1)
	line, lineRow := numbered()
	second := line
	second.Line, second.EndLine = 2, 2
	both, bothRows := numbered("", "web")
	for name, c := range map[string]ownOffCase{
		"a line with a number":                {record: lineRow, lines: []plugin.CompareLine{line}},
		"a line with a number, unseen":        {record: lineRow, lines: []plugin.CompareLine{line}, unseen: true},
		"two lines with a number, held":       {config: "a off\na off\n", record: lineRow + lineRow, lines: []plugin.CompareLine{line, second}},
		"a numbered line in two folders held": {record: bothRows, lines: []plugin.CompareLine{both}, unseen: true},
		"nothing unseen":                      {},
		"beside an unseen part":               {unseen: true},
		"a value that is a setting":           {lines: []plugin.CompareLine{offNamed(object)}, record: ofObject},
		"two settings of the rule, both held": {record: offRecord(ownConfigName, "off") + offRecord(ownConfigName, "off"), lines: []plugin.CompareLine{offNamed(canon.String("off")), offNamed(canon.String("off"))}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, failOn := range [][]model.GateKind{nil, {model.GateToolConfig}} {
				listed, failing, rows := c.listed(t, failOn)
				if !listed || len(failing) > 0 {
					t.Errorf("with %q: listed %v, failing %q; want listed and nothing failing", failOn, listed, failing)
				}
				said := slices.ContainsFunc(rows, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "is not judged whole") })
				if said != c.unseen {
					t.Errorf("the row of the unseen part: %v, want %v: %+v", said, c.unseen, rows)
				}
			}
		})
	}
}

// TestARecordedOffExcusesNothingElse: the finding of an entry still fails where
// the record does not hold all of it, where its state or its key can't be told
// from the record, and where a file or a folder was not compared.
// Risk: a check that ended 1 ends 0 on a line nobody recorded.
func TestARecordedOffExcusesNothingElse(t *testing.T) {
	t.Parallel()
	off, login := canon.String("off"), canon.String("https://me:s3cret@example.test/x")
	inFolders := offNamed(off)
	inFolders.Folders = []string{"", "web"}
	limited := canon.Object{"files": canon.Array{canon.String("old/**")}, "severity": canon.String("off")}
	ofLimited := strings.Replace(offRecord(ownConfigName, "off"), `"theirs":"\"off\""`, `"theirs":"{\"files\":[\"old/**\"],\"severity\":\"off\"}"`, 1)
	line, lineRow := numbered()
	moved, _ := numbered("", "web")
	_, webRow := numbered("web")
	for name, c := range map[string]ownOffCase{
		"recorded warn, found off":        {record: offRecord(ownConfigName, "warn"), lines: []plugin.CompareLine{offNamed(off)}, unseen: true},
		"a value of warn on that line":    {record: strings.Replace(offRecord(ownConfigName, "off"), `\"off\"`, `\"warn\"`, 1), lines: []plugin.CompareLine{offNamed(canon.String("warn"))}},
		"recorded off, not off in effect": {config: "a off\na on false\n"},
		"off in a second folder too":      {lines: []plugin.CompareLine{inFolders}},
		"off for some files only":         {record: ofLimited, lines: []plugin.CompareLine{offNamed(limited)}},
		"a numbered line in two folders":  {record: lineRow, lines: []plugin.CompareLine{moved}},
		"two folders, unseen":             {record: lineRow, lines: []plugin.CompareLine{moved}, unseen: true},
		"recorded for another folder":     {record: webRow, lines: []plugin.CompareLine{line}},
		"two settings, one recorded":      {lines: []plugin.CompareLine{offNamed(off), offNamed(off)}},
		"a rule bound to two keys":        {config: "a off\nb on true\n", twoKey: true},
		"recorded for a package's config": {record: offRecord("web/"+ownConfigName, "off")},
		"a line with no value":            {lines: []plugin.CompareLine{offNamed(nil)}, unseen: true},
		"a value with a login":            {lines: []plugin.CompareLine{offNamed(login)}, unseen: true},
		"a file unread":                   {got: plugin.CompareResponse{Unread: []plugin.Unread{{File: ownConfigName, Why: "no reader"}}}},
		"a folder not compared":           {linked: true},
		"a rule missing, unseen":          {got: plugin.CompareResponse{Missing: []plugin.Missing{{Rule: "go.errors.9"}}}, unseen: true},
		"a placed file not as built":      {have: "a on\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			listed, _, rows := c.listed(t, nil)
			if listed {
				t.Error("the finding of the entry is listed only, want it failing")
			}
			if c.linked && !slices.ContainsFunc(rows, func(n model.NotChecked) bool { return strings.HasPrefix(n.Msg, "a config of standin was not compared") }) {
				t.Errorf("no folder was left uncompared: %+v", rows)
			}
		})
	}
	t.Run("a later off of another rule, unseen", func(t *testing.T) {
		t.Parallel()
		later := offNamed(off)
		later.Rule = "go.errors.10"
		listed, failing, _ := ownOffCase{config: "a off\nz off\n", lines: []plugin.CompareLine{offNamed(off), later}, unseen: true}.listed(t, nil)
		if !listed || !slices.ContainsFunc(failing, func(s string) bool { return strings.Contains(s, "go.errors.10 is weaker") }) {
			t.Errorf("listed %v, failing %q; want the recorded one listed and the later one failing", listed, failing)
		}
	})
}
