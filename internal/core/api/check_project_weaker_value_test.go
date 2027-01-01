package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// valueRecord is the record of one weaker value of go.errors.9 in the root.
const valueRecord = standinRow + `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker-value","rule":"go.errors.9","theirs":"\"warn\"","tool":"standin"}` + "\n"

// TestAWeakerValueIsRecordedByWhatItIs: a config that is code has no line, so
// its weaker value is recorded by the value and the folder. Another value and
// a folder that joins are new; no value and one that holds a login are never
// recorded; and the setting's own finding beside a recorded line is only listed
// while the comparison saw every file and missed no rule. A run that names the
// kind with --fail-on ends on the same ones: what the record holds stays cleared.
// Risk: a later loosening passes as the recorded one, or a recorded one still
// fails by its second finding or under --fail-on.
func TestAWeakerValueIsRecordedByWhatItIs(t *testing.T) {
	t.Parallel()
	yes := true
	warn := func(folders ...string) plugin.CompareLine {
		return plugin.CompareLine{File: ownAt, Rule: "go.errors.9", Verdict: plugin.VerdictWeaker, Theirs: canon.String("warn"), Looser: &yes, Folders: folders}
	}
	off, none, login := warn(), warn(), warn()
	off.Theirs, none.Theirs = canon.String("off"), nil
	login.Theirs = canon.String("https://me:s3cret@example.test/x")
	ofLogin := strings.Replace(valueRecord, `\"warn\"`, `\"https://me:s3cret@example.test/x\"`, 1)
	ofOff := strings.Replace(valueRecord, `\"warn\"`, `\"off\"`, 1)
	numbered := func(folders ...string) plugin.CompareLine {
		l := warn(folders...)
		l.Line, l.EndLine, l.Theirs = 1, 1, canon.String("off")
		return l
	}
	row := func(folder string) string {
		return `{"file":"` + ownAt + `","folder":"` + folder + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"b off","theirs":"\"off\"","tool":"standin"}` + "\n"
	}
	unseen := []plugin.Unread{{File: ownAt, Why: "a part from a package"}}
	// the rows of a value and of a line that holds everywhere, and of a value in
	// the project's own folder
	everywhere := `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"b off","theirs":"\"off\"","tool":"standin"}` + "\n"
	inOwn := strings.Replace(strings.Replace(valueRecord, `"everywhere":true,`, "", 1), `","format"`, `","folder":"","format"`, 1)
	for name, c := range map[string]struct {
		line   plugin.CompareLine
		two    bool // the line is named twice, as two settings of the rule
		record string
		own    string
		unseen []plugin.Unread
		fails  bool
	}{
		"no record":                           {line: warn(), fails: true},
		"recorded":                            {line: warn(), record: valueRecord},
		"loosened further":                    {line: off, record: valueRecord, fails: true},
		"two settings, one record":            {line: warn(), two: true, record: valueRecord, fails: true},
		"two settings, two records":           {line: warn(), two: true, record: valueRecord + strings.TrimPrefix(valueRecord, standinRow)},
		"a new folder":                        {line: warn("", "web"), record: inOwn, fails: true},
		"the own folder, named everywhere":    {line: warn(), record: inOwn, fails: true},
		"everywhere, named for a folder":      {line: warn("web"), record: valueRecord, fails: true},
		"numbered, everywhere":                {line: numbered(), record: standinRow + everywhere, own: "b off\n"},
		"numbered, own named everywhere":      {line: numbered(), record: standinRow + row(""), own: "b off\n", fails: true},
		"numbered, everywhere named for web":  {line: numbered("web"), record: standinRow + everywhere, own: "b off\n", fails: true},
		"no value":                            {line: none, record: valueRecord, fails: true},
		"a login":                             {line: login, record: ofLogin, fails: true},
		"the setting beside a recorded":       {line: warn(), record: valueRecord, own: "b off\n"},
		"the same, a file not seen whole":     {line: warn(), record: valueRecord, own: "b off\n", unseen: []plugin.Unread{{File: ownAt, Why: "a part from a package"}}, fails: true},
		"recorded off, found off":             {line: off, record: ofOff, own: "b off\n"},
		"the same off, a file not seen whole": {line: off, record: ofOff, own: "b off\n", unseen: []plugin.Unread{{File: ownAt, Why: "a part from a package"}}},
		"a numbered off, unseen":              {line: numbered(""), record: standinRow + row(""), own: "b off\n", unseen: unseen},
		"a numbered off, a second folder":     {line: numbered("", "web"), record: standinRow + row(""), own: "b off\n", unseen: unseen, fails: true},
		"a numbered off, both folders":        {line: numbered("", "web"), record: standinRow + row("") + row("web"), own: "b off\n", unseen: unseen},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			own := c.own
			if own == "" {
				own = "b on {\"max\":2}\n"
			}
			files := map[string]string{}
			if c.record != "" {
				files[weakerFile] = c.record
			}
			strong := func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"key": "a"`, `"key": "b"`, 1)
			}
			for _, failOn := range [][]model.GateKind{nil, {model.GateToolConfig}} {
				got, _, err := placedProject{own: own, files: files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := readsPlaced(w, root)
					p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCompareUnseen)
					p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
						lines := []plugin.CompareLine{c.line}
						if c.two {
							lines = append(lines, c.line)
						}
						return plugin.CompareResponse{Lines: lines, Unseen: c.unseen}, nil
					}
					w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
					return p
				}, manifest: ownConfig(), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
					readsScratch(p, a)
					a.FailOn = failOn
				}, bundle: strong}.check(t)
				if err != nil {
					t.Fatal(err)
				}
				var failing []string
				for _, f := range got.Findings {
					if f.Rule == "go.errors.9" && f.Fails() {
						failing = append(failing, f.Msg)
					}
				}
				if (len(failing) > 0) != c.fails {
					t.Errorf("with %q, failing: %q, want some: %v; all: %+v", failOn, failing, c.fails, got.Findings)
				}
			}
		})
	}
}

// TestNoRecordHoldsTheProjectsPlace: a value that holds the project's folder, in
// a string or a key at any depth and with either slash, is not recorded, a
// config's that is code or a line's: the record is committed.
// Risk: a path of one machine, a person's name in it, is committed.
func TestNoRecordHoldsTheProjectsPlace(t *testing.T) {
	t.Parallel()
	root := model.Root("/work/someone/proj")
	at := string(root) + "/x"
	for name, c := range map[string]struct {
		theirs canon.Value
		kept   bool
	}{
		"a path below it": {theirs: canon.String(at)},
		"in an array":     {theirs: canon.Array{canon.String("a"), canon.String(at)}},
		"in an object":    {theirs: canon.Object{"in": canon.Object{"at": canon.String(at)}}},
		"a key":           {theirs: canon.Object{at: canon.Bool(true)}},
		"backslashes":     {theirs: canon.String(strings.ReplaceAll(at, "/", `\`))},
		"another folder":  {theirs: canon.String("/work/someone/other"), kept: true},
	} {
		for kind, line := range map[string]int{"a value": 0, "a line": 1} {
			got := coreapi.WeakerOf("standin", plugin.CompareLine{File: "a.cfg", Line: line, EndLine: line, Rule: "go.errors.9", Theirs: c.theirs},
				[]plugin.File{{Path: "a.cfg", Data: plugin.Bytes{Text: new("x\n")}}}, string(root))
			if (len(got) > 0) != c.kept {
				t.Errorf("%s, %s: the record holds %+v, want some: %v", name, kind, got, c.kept)
			}
		}
	}
}
