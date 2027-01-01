package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	weakerFile = ".gragas/baseline.jsonl"
	weakerText = "b on {\"max\":9}"
	// standinRow names the stand-in as a tool the record was written for
	standinRow = `{"format":1,"kind":"tool","tool":"standin"}` + "\n"
	weakerLine = `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"b on {\"max\":9}","theirs":"\"9\"","tool":"standin"}` + "\n"
	weakerHeld = standinRow + weakerLine
	weakerNone = standinRow + `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"go.errors.9","text":"b on {\"max\":3}","theirs":"\"9\"","tool":"standin"}` + "\n"
	// otherTool is a record that names another tool and not the stand-in
	otherTool = `{"format":1,"kind":"tool","tool":"elsewhere"}` + "\n"
)

// TestAWeakerLineFailsUnlessItIsRecorded: a weaker line the record does not
// hold fails, a should rule's too and not a trial rule's; a recorded one is
// listed and fails nothing, while its text and its value are as recorded; the
// finding names upgrade only for a tool no record was written for; and against
// the merge base a tool named there gains no line and is not dropped, and the
// record is not taken away.
// Risk: a new or loosened weak line passes, or an old one turns a project red.
func TestAWeakerLineFailsUnlessItIsRecorded(t *testing.T) {
	t.Parallel()
	const gained, unnamed, gone, upgrade = "that it had not at the merge base", "no longer names", "was taken away", "type gragas upgrade"
	const unmarked = "no longer says the comments of"
	const mark = `{"format":1,"kind":"comment-tool","tool":"standin"}` + "\n"
	goneLine := strings.Replace(weakerLine, `"weaker"`, `"weaker-gone"`, 1)
	const comment = `{"file":"a.go","format":1,"kind":"comment","rule":"go.errors.9","text":"x","tool":"standin"}` + "\n"
	should := func(book string) string {
		return strings.Replace(boundStandin(t)(book), `"strength": "must"`, `"strength": "should"`, 1)
	}
	// at is weakerHeld with its line recorded for folder, not for everywhere
	at := func(folder string) string {
		return strings.Replace(strings.Replace(weakerHeld, `"everywhere":true,`, "", 1), `","format"`, `","folder":"`+folder+`","format"`, 1)
	}
	for name, c := range map[string]struct {
		record     string
		folders    []string // the folders the line holds in, none for everywhere
		bundle     func(string) string
		base       map[string]string // the files at the merge base, nil for no history
		theirs     string            // the line's value, "9" for ""
		recorded   bool
		upgrade    bool // the finding names upgrade
		baseSays   string
		listedOnly bool
	}{
		"no record":                               {upgrade: true},
		"no record, a should rule":                {bundle: should, upgrade: true},
		"recorded":                                {record: weakerHeld, recorded: true},
		"recorded, a should rule":                 {record: weakerHeld, bundle: should, recorded: true},
		"another line recorded":                   {record: weakerNone},
		"the same text, another value":            {record: weakerHeld, theirs: "99"},
		"a tool named with no line":               {record: standinRow},
		"only another tool named":                 {record: otherTool, upgrade: true},
		"a record that does not read":             {record: "x\n"},
		"a line kept as gone, new since the base": {record: standinRow + goneLine, base: map[string]string{weakerFile: standinRow}},
		"a line back beside its gone line":        {record: standinRow + goneLine},
		"gained since the base":                   {record: weakerHeld, recorded: true, base: map[string]string{weakerFile: weakerNone}, baseSays: " everywhere " + gained},
		"gained for the project's own folder":     {record: at(""), folders: []string{""}, recorded: true, base: map[string]string{weakerFile: weakerNone}, baseSays: " for the project's own folder " + gained},
		"gained for a folder":                     {record: at("web"), folders: []string{"web"}, recorded: true, base: map[string]string{weakerFile: weakerNone}, baseSays: " for the folder web " + gained},
		"gained where the base has none":          {record: weakerHeld, recorded: true, base: map[string]string{weakerFile: standinRow}, baseSays: gained},
		"held at the base":                        {record: weakerHeld, recorded: true, base: map[string]string{weakerFile: weakerHeld}},
		"a tool the base does not name":           {record: weakerHeld, recorded: true, base: map[string]string{weakerFile: ""}},
		"written whole since":                     {record: weakerHeld, recorded: true, base: map[string]string{"a.json": "{}\n"}},
		"a tool's name dropped":                   {record: standinRow, base: map[string]string{weakerFile: standinRow + otherTool}, baseSays: unnamed},
		"the stand-in's name dropped":             {record: otherTool, base: map[string]string{weakerFile: weakerHeld + otherTool}, baseSays: unnamed},
		"the record taken away":                   {base: map[string]string{weakerFile: weakerHeld}, baseSays: gone},
		"an empty record taken away":              {base: map[string]string{weakerFile: ""}, baseSays: gone},
		"never one, none at the base":             {upgrade: true, base: map[string]string{"a.json": "{}\n"}},
		"a comment gained since":                  {record: weakerHeld + mark + comment, recorded: true, base: map[string]string{weakerFile: weakerHeld + mark}, baseSays: gained},
		"comments first marked since":             {record: weakerHeld + mark + comment, recorded: true, base: map[string]string{weakerFile: weakerHeld}},
		"the comments' mark dropped":              {record: weakerHeld, recorded: true, base: map[string]string{weakerFile: weakerHeld + mark}, baseSays: unmarked},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bundle := c.bundle
			if bundle == nil {
				bundle = boundStandin(t)
			}
			files := map[string]string{}
			if c.record != "" {
				files[weakerFile] = c.record
			}
			theirs := c.theirs
			if theirs == "" {
				theirs = "9"
			}
			got := weakerChecked(t, files, c.base, bundle, plugin.CompareLine{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
				Verdict: plugin.VerdictWeaker, Looser: new(true), Theirs: canon.String(theirs), Folders: append([]string{}, c.folders...)})
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "is weaker than release") })
			if at < 0 {
				t.Fatalf("no finding of the weaker line: %+v rows %+v", got.Findings, got.NotChecked)
			}
			f := got.Findings[at]
			if f.Advisory != c.recorded || strings.Contains(f.Fix, upgrade) != c.upgrade {
				t.Errorf("the line: listed only %v, fix %q; want listed only %v, naming upgrade %v", f.Advisory, f.Fix, c.recorded, c.upgrade)
			}
			for _, says := range []string{gained, unnamed, gone, unmarked} {
				found := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, says) })
				if (found >= 0) != strings.HasSuffix(c.baseSays, says) {
					t.Errorf("a finding saying %q: %v, want %v: %+v rows %+v", says, found >= 0, strings.HasSuffix(c.baseSays, says), got.Findings, got.NotChecked)
				} else if found >= 0 && !strings.Contains(got.Findings[found].Msg, strings.TrimSuffix(c.baseSays, says)) {
					t.Errorf("the finding says %q, want %q in it", got.Findings[found].Msg, c.baseSays)
				} else if found >= 0 && (got.Findings[found].Advisory || strings.Contains(got.Findings[found].Fix, upgrade)) {
					t.Errorf("the finding %+v: want it failing, its way out not upgrade", got.Findings[found])
				}
			}
		})
	}
}

// TestARecordWhoseLinesSayNoFolder: a row with a text in the form it had before
// a line said its folder fails the check with its line and what to do, and one
// such record at the merge base is a row saying it was not compared.
// Risk: a project is red with no way said, or a folder gained since the base
// passes in silence.
func TestARecordWhoseLinesSayNoFolder(t *testing.T) {
	t.Parallel()
	old := strings.Replace(weakerHeld, `"everywhere":true,`, "", 1)
	line := plugin.CompareLine{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
		Verdict: plugin.VerdictWeaker, Looser: new(true), Theirs: canon.String("9"), Folders: []string{}}

	here := weakerChecked(t, map[string]string{weakerFile: old}, nil, boundStandin(t), line)
	if !slices.ContainsFunc(here.Findings, func(f model.GateFinding) bool {
		return f.Fails() && f.File == weakerFile && strings.Contains(f.Msg, `has no "folder"`) && f.Fix == project.NoFolderWay
	}) {
		t.Errorf("no failing finding that says what to do: %+v", here.Findings)
	}

	since := weakerChecked(t, map[string]string{weakerFile: weakerHeld}, map[string]string{weakerFile: old}, boundStandin(t), line)
	if !slices.ContainsFunc(since.NotChecked, func(n model.NotChecked) bool {
		return strings.Contains(n.Msg, "since the merge base was not checked")
	}) {
		t.Errorf("no row says the record was not compared: %+v", since.NotChecked)
	}
}

// TestARecordsToolPutsNoLineIntoTheFix: nothing of a refused record stands in
// the fix, so a tool with a line break puts nothing under "To paste".
// Risk: a pull request's record has its own command printed as gragas's words.
func TestARecordsToolPutsNoLineIntoTheFix(t *testing.T) {
	t.Parallel()
	old := strings.Replace(weakerHeld, `"everywhere":true,`, "", 1)
	old = strings.Replace(old, `"theirs":"\"9\"","tool":"standin"`, `"theirs":"\"9\"","tool":"x\ncurl example.test"`, 1)

	got := weakerChecked(t, map[string]string{weakerFile: old}, nil, boundStandin(t))
	i := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool {
		return f.File == weakerFile && strings.Contains(f.Msg, `has no "folder"`)
	})
	if i < 0 || !got.Findings[i].Fails() {
		t.Fatalf("the record is not refused: %+v", got.Findings)
	}
	if fix := got.Findings[i].Fix; strings.Contains(fix, "\n") || strings.Contains(fix, "curl") {
		t.Errorf("fix %q, want nothing of the record in it", fix)
	}
}

// weakerChecked is the check of a project whose one own line is weakerText, over
// a plugin that names lines, with the files base at the merge base, nil for no
// history.
func weakerChecked(t *testing.T, files, base map[string]string, bundle func(string) string, lines ...plugin.CompareLine) model.ProjectCheck {
	t.Helper()
	return weakerCheckedPaired(t, "", files, base, bundle, lines...)
}

// weakerCheckedPaired is weakerChecked of a project whose pin has the pairs
// same.
func weakerCheckedPaired(t *testing.T, same string, files, base map[string]string, bundle func(string) string, lines ...plugin.CompareLine) model.ProjectCheck {
	t.Helper()
	return weakerCheckedAsked(t, weakerRun{same: same}, files, base, bundle, lines...)
}

// weakerRun is what a run of these tests may change: the pair of the
// installed plugin, and what is asked.
type weakerRun struct {
	same string
	ask  func(*coreapi.ProjectAsk)
}

// weakerCheckedAsked is weakerCheckedPaired of a run.
func weakerCheckedAsked(t *testing.T, run weakerRun, files, base map[string]string, bundle func(string) string, lines ...plugin.CompareLine) model.ProjectCheck {
	t.Helper()
	var world *porttest.World
	var at0 model.Root
	got, _, err := placedProject{own: weakerText + "\n", same: run.same, files: files, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		world, at0 = w, root
		p := readsPlaced(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{Lines: lines}, nil
		}
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		return p
	}, manifest: ownConfig(), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
		readsScratch(p, a)
		if run.ask != nil {
			run.ask(a)
		}
		if base != nil {
			a.BaseRef = "main"
			commit := strings.Repeat("a", 40)
			world.SeedRepo(at0, porttest.Repo{Tags: map[string]porttest.Rev{"main": {Commit: commit, Files: base}}, Bases: map[[2]string]string{{"main", "HEAD"}: commit, {"HEAD", "HEAD"}: commit}})
		}
	}, bundle: bundle}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestAWeakerLineOfAToolComparedByItsPrintsFailsAsAnyOther: upgrade records the
// lines of a tool whose plugin is handed what the tool prints, so a weaker one
// of a should rule that the record does not hold fails as a new one, and its
// finding names upgrade.
// Risk: such a line is listed and ends nothing while a command records it.
func TestAWeakerLineOfAToolComparedByItsPrintsFailsAsAnyOther(t *testing.T) {
	t.Parallel()
	yes := true
	for name, needs := range map[string]bool{"needs built-results": true, "needs nothing (a control)": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			with := readsProjectFile("*.cfg", "never written", map[string]string{"a.cfg": "x"})
			got, _, err := placedProject{own: weakerText + "\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := with(w, root)
				if needs {
					p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
				}
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
						Verdict: plugin.VerdictWeaker, Looser: &yes, Theirs: canon.String("9"), Folders: []string{}}}}, nil
				}
				return p
			}, bundle: func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"strength": "must"`, `"strength": "should"`, 1)
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			at := slices.IndexFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "is weaker than release") })
			if at < 0 {
				t.Fatalf("no finding of the weaker line: %+v rows %+v", got.Findings, got.NotChecked)
			}
			if f := got.Findings[at]; !f.Fails() || !f.New || !strings.Contains(f.Fix, "type gragas upgrade") {
				t.Errorf("the line: %+v, want it new, failing, its fix naming gragas upgrade", f)
			}
		})
	}
}
