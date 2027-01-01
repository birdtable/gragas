package coreapi_test

import (
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	leaveIgnore     = ".gragas/.gitignore"
	leaveAttributes = ".gragas/.gitattributes"
	leaveChecks     = ".gragas/checks.json"
	leaveState      = "{\"format\":2}\n"
	leaveOwn        = `{"checks":[],"format":1}` + "\n"
	leaveHistory    = `{"entity":"rule:go.errors.9","format":3,"kind":"waive","number":1,"plan":"sha256:0000000000000000000000000000000000000000000000000000000000000000","when":"2026-12-30T00:00:00Z","who":"a"}` + "\n"

	leaveFiles   = "what is written where"
	leaveStays   = "what stays"
	leaveRecords = "what goes with the pin and the records"
	leaveRules   = "what is no longer checked"
	leaveLines   = "lines to take out by hand"
)

// leaver is a project that follows release 1.0.0 with one placed file, each
// record gragas keeps and a checks file of its own. No plugin is there, so a run
// that starts one fails. No branch has a commit in common with its own, so the
// base ref its lines speak of has no name.
func leaver(t *testing.T) upProject {
	t.Helper()
	u := waivable(t, "base.errors.9", map[string]string{
		recordFile:                foundRows,
		upState:                   leaveState,
		format.ProjectHistoryFile: leaveHistory,
		leaveIgnore:               "state.json\nholds.json\nruns/\n",
		leaveAttributes:           "/baseline.jsonl text eol=lf\n/checks.json text eol=lf\n/history.jsonl text eol=lf\n/lock.json text eol=lf\n/pin.json text eol=lf\n",
		leaveChecks:               leaveOwn,
		"main.go":                 "package main\n",
	})
	u.bare = true
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedRepo(upRepo, porttest.Repo{Bases: noBaseRef()})
	}
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		ask(a)
		a.Files.Checks = leaveChecks
	}
	return u
}

// with is u with files laid over its own, one that is "" left out.
func (u upProject) with(files map[string]string) upProject {
	laid := map[string]string{}
	maps.Copy(laid, u.files)
	maps.Copy(laid, files)
	u.files = laid
	return u
}

// leaves is the leaving of the project at root in w, whose release is not
// fetched.
func (u upProject) leaves(t *testing.T, w *porttest.World, root string, keep bool, run string) *coreapi.Change {
	t.Helper()
	ask := u.asked(w)
	ask.Releases.Fetch = false
	ch, err := coreapi.Leave(w.Ports(), model.ChangeAsk{Root: model.Root(root), Command: "gragas leave", Applies: "gragas leave --apply", Who: testWho, Run: run},
		coreapi.LedgerAsk{Start: root, PinFile: pinFile, Project: ask}, keep)
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// saidIn are the lines of p's section titled title.
func saidIn(p model.Plan, title string) []string {
	for _, s := range p.Sections {
		if s.Title == title {
			return s.Lines
		}
	}
	return nil
}

// leaveSays holds that p's section titled title has a line that holds line.
func leaveSays(t *testing.T, p model.Plan, title, line string) {
	t.Helper()
	got := saidIn(p, title)
	if !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, line) }) {
		t.Errorf("%s says\n%s\nwant a line with %q", title, strings.Join(got, "\n"), line)
	}
}

// TestLeavingAProjectTakesWhatGragasWroteThere: the plan names each file that
// goes and why the others stay, the skips and levels, the rules that held, the
// old findings and the lines to take out; the yes takes those files and no
// other, and a second run has nothing to do.
// Risk: a person's own file is taken, or something is lost that no one was told
// of.
func TestLeavingAProjectTakesWhatGragasWroteThere(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	w, root, _, _ := presetIn(t, u)
	ch := u.leaves(t, w, upRepo, false, "leave-1")
	p := planOf(t, ch)
	gone := []string{placedAt, recordFile, format.ProjectHistoryFile, upState, leaveIgnore, pinFile, upLock}
	want := make([]string, len(gone))
	for i, at := range gone {
		want[i] = "remove " + at
	}
	if got := saidIn(p, leaveFiles); !slices.Equal(got, want) {
		t.Errorf("the plan takes\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	leaveSays(t, p, leaveStays, leaveChecks+" holds the checks the project made itself")
	leaveSays(t, p, leaveStays, leaveAttributes+" speaks of "+leaveChecks+", which stays")
	leaveSays(t, p, leaveRecords, recordFile+", the record of old findings, with 2 lines")
	leaveSays(t, p, leaveRecords, pinFile+" is gone for good")
	leaveSays(t, p, leaveRules, "base.errors.9")
	leaveSays(t, p, leaveRules, "3 old findings the record held back")
	leaveSays(t, p, leaveLines, ".gragas/presets/standin/")
	leaveSays(t, p, leaveLines, "pointer")
	for _, title := range []string{leaveRules, leaveLines} {
		if got := strings.Join(saidIn(p, title), "\n"); strings.Contains(got, "could not be read") {
			t.Errorf("the release of the lock is here, and %s says\n%s", title, got)
		}
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the run ended %+v, want done", out)
	}
	for _, at := range gone {
		if _, there := w.File(root, at); there {
			t.Errorf("%s is still there", at)
		}
	}
	for at, text := range map[string]string{leaveChecks: leaveOwn, "main.go": "package main\n"} {
		if got, _ := w.File(root, at); got != text {
			t.Errorf("%s holds %q, want it as it was", at, got)
		}
	}
	if what, _ := ch.Closing(); !strings.Contains(what, ".gragas/presets/standin/") {
		t.Errorf("the run ends with %q, want it to name the folder it emptied", what)
	}
	if out := u.leaves(t, w, upRepo, false, "leave-2").Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("the second run ended %+v, want done with nothing to do", out)
	}
}

// TestLeavingLeavesAFileThatIsNotAsGragasWroteIt: a file or a record that
// changed stays with its reason, and the rest goes; without the release the plan
// names the folder whose lines are to go, and says that it could not read them.
// Risk: a person's edit is lost, or a plan that knows less than it says.
func TestLeavingLeavesAFileThatIsNotAsGragasWroteIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files       map[string]string
		stays, says string
		title, line string
	}{
		"an edited placed file":    {map[string]string{placedAt: placedText + "mine\n"}, placedAt, "was edited since gragas wrote it", "", ""},
		"a record of old lines":    {map[string]string{recordFile: "mine\n"}, recordFile, "does not read as gragas writes it", "", ""},
		"a history":                {map[string]string{format.ProjectHistoryFile: "mine\n"}, format.ProjectHistoryFile, "does not read as gragas writes it", "", ""},
		"a state file":             {map[string]string{upState: "mine\n"}, upState, "does not read as gragas writes it", "", ""},
		"a git file with a line":   {map[string]string{leaveIgnore: "state.json\nholds.json\nruns/\nmine\n"}, leaveIgnore, "does not hold what gragas writes there", "", ""},
		"a file in no list":        {map[string]string{".gragas/presets/standin/mine.conf": "a\n"}, ".gragas/presets/standin/mine.conf", "is in no list of what gragas wrote", "", ""},
		"a pin that does not read": {map[string]string{pinFile: "mine\n"}, pinFile, "does not read as gragas writes it", leaveLines, "each line that names a file of .gragas/presets/"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := leaver(t).with(c.files)
			w := upWorld(t, u)
			ch := u.leaves(t, w, upRepo, false, "leave-1")
			p := planOf(t, ch)
			leaveSays(t, p, leaveStays, c.stays+" "+c.says)
			if c.title != "" {
				leaveSays(t, p, c.title, c.line)
			}
			leaveSays(t, p, leaveRules, "could not be read")
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the run ended %+v, want done", out)
			}
			if got, _ := w.File(upRepo, c.stays); got != c.files[c.stays] {
				t.Errorf("%s holds %q, want it as it was", c.stays, got)
			}
			if _, there := w.File(upRepo, upLock); there {
				t.Error("the lock is still there")
			}
		})
	}
}

// TestLeavingRefusesAProjectItCannotJudge: what is no plain file, a lock that is
// not there or does not read, and a folder that is no project above some that
// are, each end the run refused, before and after the yes, with every file as it
// was. Risk: a delete through a link takes a file of another folder, or a run
// takes the half it could judge.
func TestLeavingRefusesAProjectItCannotJudge(t *testing.T) {
	t.Parallel()
	link := func(p, target string) func(*porttest.World) {
		return func(w *porttest.World) { w.Link(upRepo, p, target) }
	}
	// listing is the lock with a row for the file at p before the row it has
	lock, row := leaver(t).files[upLock], `"tools":[`
	listing := func(p string) map[string]string {
		if strings.Count(lock, row) != 1 {
			t.Fatalf("the lock has no one list of tools: %s", lock)
		}
		return map[string]string{upLock: strings.Replace(lock, row, row+`{"digest":"sha256:`+strings.Repeat("0", 64)+`","path":"`+p+`"},`, 1)}
	}
	other := strings.Replace(placedAt, "/standin.conf", "/Standin.conf", 1)
	for name, c := range map[string]struct {
		files map[string]string
		plant func(w *porttest.World)
		want  []string
	}{
		"a path outside the project":       {listing("../main.go"), nil, []string{upLock, "../main.go", "not a slash path inside the project"}},
		"two paths a disk may read as one": {listing(other), nil, []string{placedAt + " is in the lock twice"}},
		"a placed file that is a link":     {map[string]string{placedAt: ""}, link(placedAt, "../../../main.go"), []string{placedAt + " is a link", "move " + placedAt + " away"}},
		"a folder on the way that is a link": {map[string]string{placedAt: "", "other/standin.conf": placedText}, link(".gragas/presets/standin", "../../other"),
			[]string{placedAt + " is a link, or lies below one"}},
		"a second name":                {nil, func(w *porttest.World) { w.Name(upRepo, placedAt, "main.conf") }, []string{placedAt + " has a second name"}},
		"a folder where a file was":    {map[string]string{placedAt: "", placedAt + "/a": "a\n"}, nil, []string{placedAt + " is a folder"}},
		"a record that is a link":      {map[string]string{recordFile: ""}, link(recordFile, "../main.go"), []string{recordFile + " is a link"}},
		"a pin that is a link":         {map[string]string{pinFile: ""}, link(pinFile, "../main.go"), []string{pinFile + " is a link"}},
		"no lock":                      {map[string]string{upLock: ""}, nil, []string{"no " + upLock, pinFile, recordFile, "git history"}},
		"a lock that does not read":    {map[string]string{upLock: "mine\n"}, nil, []string{upLock}},
		"no project above some of its": {map[string]string{upLock: "", pinFile: "", recordFile: "", upState: "", format.ProjectHistoryFile: "", "web/" + pinFile: upPin("1.0.0"), "web/" + upLock: "{}\n"}, nil, []string{"web", "one project at a time"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := leaver(t).with(c.files)
			ask := u.ask
			u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.OpenHistory = nil }
			w := upWorld(t, u)
			if c.plant != nil {
				c.plant(w)
			}
			before := map[string]string{}
			for at := range u.files {
				before[at], _ = w.File(upRepo, at)
			}
			ch := u.leaves(t, w, upRepo, false, "leave-1")
			out, _ := ch.Preview(t.Context())
			for _, out := range []coreapi.Outcome{out, ch.Apply(t.Context(), "")} {
				if out.Word != model.Refused || out.Refusal == nil {
					t.Fatalf("the run ended %+v, want refused", out)
				}
				said := out.Refusal.Observed() + " " + out.Refusal.Hint()
				for _, want := range c.want {
					if !strings.Contains(said, want) {
						t.Errorf("the refusal says %q, want it to say %q", said, want)
					}
				}
			}
			for at, text := range before {
				if got, _ := w.File(upRepo, at); got != text {
					t.Errorf("%s holds %q after a refusal, want %q", at, got, text)
				}
			}
		})
	}
}

// TestLeavingLeavesTheProjectsBelow: a project in a folder below, and one there
// whose pin does not read, are named with the command to type in them and stay
// as they are, whether git lists the files or not.
// Risk: a leaving takes out a project no one asked it to, or a person takes the
// whole repository to have left.
func TestLeavingLeavesTheProjectsBelow(t *testing.T) {
	t.Parallel()
	for name, git := range map[string]bool{"with git's list": true, "with no git": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			below := map[string]string{"web/" + pinFile: upPin("1.0.0"), "docs/" + pinFile: "mine\n"}
			u := leaver(t).with(below)
			ask := u.ask
			u.ask = func(a *coreapi.ProjectAsk) {
				if ask(a); !git {
					a.OpenHistory = nil
				}
			}
			w := upWorld(t, u)
			w.SeedRepo(upRepo, porttest.Repo{Index: below})
			ch := u.leaves(t, w, upRepo, false, "leave-1")
			p := planOf(t, ch)
			for _, dir := range []string{"docs", "web"} {
				leaveSays(t, p, "other projects here", dir+" is a project of its own and stays as it is: type gragas leave there")
			}
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the run ended %+v, want done", out)
			}
			for at, text := range below {
				if got, _ := w.File(upRepo, at); got != text {
					t.Errorf("%s holds %q, want it as it was", at, got)
				}
			}
		})
	}
}

// TestLeavingWritesOnlyThePlanThatWasShown: a placed file edited after the plan
// ends the yes refused with nothing taken, the lock too.
// Risk: an edit made while a person reads the plan is deleted unseen.
func TestLeavingWritesOnlyThePlanThatWasShown(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	w := upWorld(t, u)
	ch := u.leaves(t, w, upRepo, false, "leave-1")
	agreed := planOf(t, ch).Digest
	if err := w.Ports().Writer.Replace(upRepo, placedAt, []byte("mine\n")); err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), agreed); out.Word != model.Refused {
		t.Fatalf("the run ended %+v, want refused", out)
	}
	for at, text := range map[string]string{placedAt: "mine\n", upLock: u.files[upLock]} {
		if got, _ := w.File(upRepo, at); got != text {
			t.Errorf("%s holds %q, want %q", at, got, text)
		}
	}
}

// TestLeavingWithNoRecordHasNothingToDo: a folder gragas never wrote in, one
// whose .gragas/ holds only the project's own file, and one below a project end
// done with nothing written; the last names the project around it.
// Risk: a run that ends refused where there is nothing left to do.
func TestLeavingWithNoRecordHasNothingToDo(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		at    string
		says  string
	}{
		"no .gragas at all":      {map[string]string{"main.go": "package main\n"}, upRepo, ""},
		"only the project's own": {map[string]string{leaveChecks: leaveOwn}, upRepo, ""},
		"below a project":        {map[string]string{upLock: "{}\n"}, upRepo + "/web", "is in the repository's root: type gragas leave there"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0"}.with(map[string]string{pinFile: ""}).with(c.files)
			u.ask = func(a *coreapi.ProjectAsk) { a.OpenHistory = nil }
			w := upWorld(t, u)
			w.Seed(upRepo+"/web", map[string]string{"a.go": "package web\n"})
			ch := u.leaves(t, w, c.at, false, "leave-1")
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
				t.Fatalf("the run ended %+v, want done with nothing to do", out)
			}
			if got := ch.Unchanged(); (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
				t.Errorf("the run says %q, want %q", got, c.says)
			}
			if got := ch.Notes(); len(got) > 0 {
				t.Errorf("a run with nothing to do says %q", got)
			}
		})
	}
}

// TestLeavingKeepsTheSettingsItIsAskedToKeep: with keep a placed file stays
// without gragas's line at its top, and no line that loads it is among those to
// take out. Risk: a person takes out the line of a file that still works.
func TestLeavingKeepsTheSettingsItIsAskedToKeep(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	w, root, _, _ := presetIn(t, u)
	ch := u.leaves(t, w, upRepo, true, "leave-1")
	p := planOf(t, ch)
	leaveSays(t, p, leaveStays, placedAt)
	for _, line := range saidIn(p, leaveLines) {
		if strings.Contains(line, "presets/standin") {
			t.Errorf("the plan has a kept file's line taken out: %q", line)
		}
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the run ended %+v, want done", out)
	}
	if got, _ := w.File(root, placedAt); got != placedText {
		t.Errorf("%s holds %q, want %q", placedAt, got, placedText)
	}
	if _, there := w.File(root, upLock); there {
		t.Error("the lock is still there")
	}
}

// TestLeavingSaysToMoveTheProjectsOwnLinesBack: init has a person move the
// lines of a tool's own config into a file under .gragas/, which stays: the
// plan says to move them back. With keep the built file holds them and nothing
// is asked. Risk: a project that left lints without the lines it wrote.
func TestLeavingSaysToMoveTheProjectsOwnLinesBack(t *testing.T) {
	t.Parallel()
	const own = ".gragas/presets/standin/project.json"
	const says = own + ": where you moved lines here out of a config of standin's own, move them back there, " +
		"then delete this file and the folders that leaves empty"
	for name, keep := range map[string]bool{"leaving": false, "keeping the settings": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := asksLines(t, leaveProgram, "", map[string]string{own: "mine\n"})
			w, _, _, _ := presetIn(t, u)
			p := planOf(t, u.leaves(t, w, upRepo, keep, "leave-1"))
			stays := saidIn(p, leaveStays)
			if got := slices.Contains(stays, says); got == keep {
				t.Errorf("what stays asks for the lines back: %v, want %v\n%s", got, !keep, strings.Join(stays, "\n"))
			}
		})
	}
}

// TestLeavingSaysWhatAKeptFilesLinterNeedsInstalled: with keep the line that
// installed a linter whose file stays is said to be kept installed, and neither
// it nor the linter's run line is among the lines to take out.
// Risk: a person takes out the packages and the kept settings load no more.
func TestLeavingSaysWhatAKeptFilesLinterNeedsInstalled(t *testing.T) {
	t.Parallel()
	const install = "npm install --save-dev standin@1.0.0"
	const says = "keep installed what this line installed, as long as you use the files of standin that stay: " + install
	for name, keep := range map[string]bool{"leaving": false, "keeping the settings": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := asksLines(t, leaveProgram, "", nil, `"run_line": "standin --all"`,
				`"run_line": "standin --all", "install": ["npm", "install", "--save-dev", "standin@1.0.0"]`)
			w, _, _, _ := presetIn(t, u)
			p := planOf(t, u.leaves(t, w, upRepo, keep, "leave-1"))
			stays, lines := saidIn(p, leaveStays), strings.Join(saidIn(p, leaveLines), "\n")
			if got := slices.Contains(stays, says); got != keep {
				t.Errorf("what stays names what to keep installed: %v, want %v\n%s", got, keep, strings.Join(stays, "\n"))
			}
			for _, text := range []string{install, "standin --all"} {
				if got := strings.Contains(lines, text); got == keep {
					t.Errorf("%q is among the lines to take out: %v, want %v\n%s", text, got, !keep, lines)
				}
			}
		})
	}
}

// TestLeavingHidesAListedName: a name of the names list in a path, a skip or its
// reason is masked in every section shown and in every note, and the plan's own
// form, which its digest names, holds it.
// Risk: a name a person hid is on the screen or in a CI's log.
func TestLeavingHidesAListedName(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	at := ".gragas/presets/standin/" + madeUpName + ".conf"
	u = u.with(map[string]string{at: "a\n", pinFile: strings.Replace(upPin("1.0.0"), "\"tags\"",
		"\"skip\": [{\"rule\": \"base.errors.9\", \"in\": [\""+madeUpName+"\"], \"reason\": \"For "+madeUpName+".\"}],\n  \"tags\"", 1)})
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.NamesFile = "/names" }
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedOutside("/names", hashOf(madeUpName))
	}
	w := upWorld(t, u)
	ch := u.leaves(t, w, upRepo, false, "leave-1")
	p := planOf(t, ch)
	leaveSays(t, p, leaveStays, at)
	leaveSays(t, p, leaveRecords, "the skip of the rule base.errors.9 in "+madeUpName)
	for _, s := range p.Sections {
		if got := strings.Join(s.Shown.Lines, "\n"); strings.Contains(got, madeUpName) {
			t.Errorf("%s shows the name:\n%s", s.Title, got)
		}
	}
	notes := strings.Join(ch.Notes(), "\n")
	if strings.Contains(notes, madeUpName) || !strings.Contains(notes, "<name>") {
		t.Errorf("the notes say\n%s\nwant the name masked", notes)
	}
}

// TestLeavingSaysWhatItTookUnconfirmed: where the release and a harness's plugin
// are not here, a file at the project's root and one of the harness go on the
// lock's word, and both the plan and a run given --apply at once say so of each,
// and name a listed file that was gone, a listed name in a path masked.
// Risk: a file goes that gragas may not have written, and nobody was told.
func TestLeavingSaysWhatItTookUnconfirmed(t *testing.T) {
	t.Parallel()
	const helped, missing = ".helper/go.md", ".gragas/presets/standin/gone.conf"
	at := madeUpName + ".conf"
	u := leaver(t)
	sum := digest.Prefixed([]byte(placedText))
	lock := strings.Replace(u.files[upLock], placedAt, at, 1)
	lock = strings.Replace(lock, `"tools":[`, `"tools":[{"digest":"`+sum+`","path":"`+missing+`"},`, 1)
	lock = strings.Replace(lock, `"written":[]`, `"written":[{"digest":"`+sum+`","path":"`+helped+`","plugin":"helper"}]`, 1)
	rest := ","
	if strings.Contains(lock, `"plugins":[]`) {
		rest = ""
	}
	lock = strings.Replace(lock, `"plugins":[`, `"plugins":[{"digest":"`+sum+`","name":"helper","version":"1.0.0"}`+rest, 1)
	u = u.with(map[string]string{placedAt: "", at: placedText, helped: placedText, upLock: lock})
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.NamesFile = "/names" }
	u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedOutside("/names", hashOf(madeUpName))
		w.SeedBundles(upRepo, nil)
	}
	w := upWorld(t, u)
	p := planOf(t, u.leaves(t, w, upRepo, false, "leave-1"))
	leaveSays(t, p, leaveFiles, "remove "+at+", which the release is not here to confirm")
	leaveSays(t, p, leaveFiles, "remove "+helped+", which the plugin helper is not here to confirm")

	ch := u.leaves(t, w, upRepo, false, "leave-2")
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the run ended %+v, want done", out)
	}
	for _, gone := range []string{at, helped} {
		if _, there := w.File(upRepo, gone); there {
			t.Errorf("%s is still there", gone)
		}
	}
	notes := strings.Join(ch.Notes(), "\n")
	for _, want := range []string{
		"removed <name>, which the release is not here to confirm",
		"removed " + helped + ", which the plugin helper is not here to confirm",
		missing + " is in the lock's list and is gone already",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("the run says\n%s\nwant %q", notes, want)
		}
	}
	if strings.Contains(notes, madeUpName) || strings.Contains(notes, "removed "+upLock) {
		t.Errorf("the run says\n%s\nwant no listed name, and no file that is gragas's for sure", notes)
	}
}

// TestLeavingAfterAKilledRunTakesEveryListedFile: a leaving killed once the lock
// was gone leaves an open run. The next one is not ready and names the line to
// type, and that line rolls the open run back and takes every file the lock lists.
// Risk: the way on that gragas gives ends refused, for a reason that is not so.
func TestLeavingAfterAKilledRunTakesEveryListedFile(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	w := upWorld(t, u)
	killed, err := w.Ports().FileJournal.Begin(upRepo, "leave-1", extraOf(t, model.RunExtra{Command: "gragas leave --apply", Plan: "ab"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{placedAt, pinFile, upLock} {
		if err := killed.Remove(at); err != nil {
			t.Fatal(err)
		}
	}
	w.Kill(upRepo)

	ch := u.leaves(t, w, upRepo, false, "leave-2")
	out, ok := ch.Preview(t.Context())
	if ok || out.Word != model.NotReady || out.Refusal == nil || !strings.Contains(out.Refusal.Hint(), "gragas leave --apply") {
		t.Fatalf("the plan over the open run ended %+v, want not ready with the line to type", out)
	}
	out = u.leaves(t, w, upRepo, false, "leave-3").Apply(t.Context(), "")
	if out.Word != model.Done || len(out.Recovered) != 1 {
		why := ""
		if out.Refusal != nil {
			why = out.Refusal.Observed()
		}
		t.Fatalf("the run ended %s with %d runs rolled back, want done with one: %s", out.Word, len(out.Recovered), why)
	}
	for _, at := range []string{placedAt, recordFile, pinFile, upLock} {
		if _, there := w.File(upRepo, at); there {
			t.Errorf("%s is still there", at)
		}
	}
	if open := openRuns(t, w, upRepo); len(open) != 0 {
		t.Errorf("open runs %v, want none", open)
	}
}

// unreadAt is a tree whose file at cannot be read.
type unreadAt struct {
	port.Tree
	at string
}

func (u unreadAt) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	if p == u.at {
		return nil, errors.New("read " + p + ": input/output error")
	}
	return u.Tree.ReadWithin(root, p, limit, names)
}

// TestALeavingThatStopsHidesAListedName: a placed file with a listed name in its
// path that is a link ends the run refused, and one that cannot be read ends it
// failed, each with the name masked and nothing taken.
// Risk: a name a person hid is in the last line of a run that wrote nothing.
func TestALeavingThatStopsHidesAListedName(t *testing.T) {
	t.Parallel()
	at := ".gragas/presets/standin/" + madeUpName + ".conf"
	for name, c := range map[string]struct {
		link bool
		word model.Word
		says string
	}{
		"a link":                     {true, model.Refused, "is a link"},
		"a file that cannot be read": {false, model.Failed, "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := leaver(t)
			u = u.with(map[string]string{placedAt: "", at: placedText, upLock: strings.ReplaceAll(u.files[upLock], placedAt, at)})
			if c.link {
				u = u.with(map[string]string{at: ""})
			}
			w := upWorld(t, u)
			w.SeedOutside("/names", hashOf(madeUpName))
			ports := w.Ports()
			if c.link {
				w.Link(upRepo, at, "../../../main.go")
			} else {
				ports.Tree = unreadAt{ports.Tree, at}
			}
			ask := u.asked(w)
			ask.NamesFile, ask.Releases.Fetch = "/names", false
			ch, err := coreapi.Leave(ports, model.ChangeAsk{Root: upRepo, Command: "gragas leave", Applies: "gragas leave --apply", Who: testWho, Run: "leave-1"},
				coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: ask}, false)
			if err != nil {
				t.Fatal(err)
			}
			out := ch.Apply(t.Context(), "")
			if out.Word != c.word {
				t.Fatalf("the run ended %+v, want %s", out, c.word)
			}
			said := ""
			if out.Refusal != nil {
				said = out.Refusal.Observed() + " " + out.Refusal.Hint()
			}
			if out.Cause != nil {
				said += out.Cause.Error()
			}
			if strings.Contains(said, madeUpName) || !strings.Contains(said, "<name>") || !strings.Contains(said, c.says) {
				t.Errorf("the run says %q, want it to say %q with the name masked", said, c.says)
			}
			if _, there := w.File(upRepo, upLock); !there {
				t.Error("the lock is gone")
			}
		})
	}
}

// unwalked is a tree whose folders cannot be walked, for the reason why.
type unwalked struct {
	port.Tree
	why error
}

func (u unwalked) FS(model.Root) (fs.FS, error) { return nil, u.why }

// TestALeavingThatCannotLookBelowHidesAListedName: a folder with no record, where
// projects below cannot be looked for, ends the run failed and not with nothing to
// do, and a listed name in the reason is masked.
// Risk: a person takes the projects below to have left, or a hidden name is shown.
func TestALeavingThatCannotLookBelowHidesAListedName(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0"}.with(map[string]string{pinFile: "", "main.go": "package main\n"})
	u.ask = func(a *coreapi.ProjectAsk) { a.OpenHistory = nil }
	w := upWorld(t, u)
	w.SeedOutside("/names", hashOf(madeUpName))
	ports := w.Ports()
	ports.Tree = unwalked{ports.Tree, errors.New("open " + madeUpName + ": permission denied")}
	ask := u.asked(w)
	ask.NamesFile = "/names"
	ch, err := coreapi.Leave(ports, model.ChangeAsk{Root: upRepo, Command: "gragas leave", Applies: "gragas leave --apply", Who: testWho, Run: "leave-1"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: ask}, false)
	if err != nil {
		t.Fatal(err)
	}
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Failed || out.Cause == nil {
		t.Fatalf("the run ended %+v, want failed", out)
	}
	if said := out.Cause.Error(); strings.Contains(said, madeUpName) || !strings.Contains(said, "<name>") {
		t.Errorf("the run says %q, want the name masked", said)
	}
}

// TestLeavingStartsNoPlugin: a project whose tool has a plugin installed that
// builds its file leaves without a call to it.
// Risk: leaving asks a person to approve a plugin, or runs one, to take it out.
func TestLeavingStartsNoPlugin(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	u.bare = false
	w, root, _, _ := presetIn(t, u)
	standin := joins(w, root)
	if out := u.leaves(t, w, upRepo, false, "leave-1").Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the run ended %+v, want done", out)
	}
	if opened, _ := standin.Opened(); opened != 0 {
		t.Errorf("the plugin was opened %d times and called for %v, want neither", opened, standin.Calls())
	}
}

// TestLeavingNamesNoLineOfAToolThatPlacedNothing: a tool of the release whose
// files are built, and that has none in the lock, was held off: no one was asked
// to write its lines, so none is among those to take out.
// Risk: a person looks for a line they never wrote, or takes out one of their own.
func TestLeavingNamesNoLineOfAToolThatPlacedNothing(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	u = u.with(map[string]string{placedAt: "", upLock: strings.Replace(u.files[upLock],
		`"tools":[{"digest":"`+digest.Prefixed([]byte(placedText))+`","path":"`+placedAt+`"}]`, `"tools":[]`, 1)})
	w, _, _, _ := presetIn(t, u)
	p := planOf(t, u.leaves(t, w, upRepo, false, "leave-1"))
	leaveSays(t, p, leaveLines, "pointer")
	for _, line := range saidIn(p, leaveLines) {
		if strings.Contains(line, "standin") {
			t.Errorf("the plan has a line taken out that no one was asked for: %q", line)
		}
	}
}

// TestLeavingNamesThePackageAKeptFileLoads: a kept file that loads a checker of
// the rulebook from its installed package is named with the package, which is to
// be kept, and nothing the kept file's tool needs is among the lines to take out.
// A file that goes, or loads none, names no package.
// Risk: a person takes out the package with the rest, and the linter whose
// settings they kept stops at an import that finds nothing.
func TestLeavingNamesThePackageAKeptFileLoads(t *testing.T) {
	t.Parallel()
	const place = "node_modules/fixture-parent"
	const loads = "import house from \"fixture-parent/checkers/house/dist/plugin/index.js\";\n"
	others := strings.Replace(loads, "fixture-parent", "own-fixture-parent", 1)
	const says = placedAt + " loads a checker of the rulebook from the installed package "
	for name, c := range map[string]struct {
		text, wrote, place, say string
		keep                    bool
	}{
		"kept, and it loads one":            {text: loads, wrote: loads, place: place, keep: true, say: says + place},
		"kept, and the lock names no place": {text: loads, wrote: loads, keep: true, say: says + "of fixture-parent"},
		"edited, so it stays":               {text: loads, wrote: placedText, place: place, say: says + place},
		"kept, and it loads none":           {text: placedText, wrote: placedText, place: place, keep: true},
		"kept, and it loads another's":      {text: others, wrote: others, place: place, keep: true},
		"taken out":                         {text: loads, wrote: loads, place: place},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := leaver(t)
			const tools = `"tools":[{"digest":"`
			lock := strings.Replace(u.files[upLock], tools+digest.Prefixed([]byte(placedText)), tools+digest.Prefixed([]byte(c.wrote)), 1)
			lock = strings.Replace(lock, `"package":""`, `"package":"`+c.place+`"`, 1)
			if !strings.Contains(lock, `"package":"`+c.place+`"`) || !strings.Contains(lock, tools+digest.Prefixed([]byte(c.wrote))) {
				t.Fatalf("the lock is not the one meant: %s", lock)
			}
			u = u.with(map[string]string{upLock: lock, placedAt: c.text})
			w, _, _, _ := presetIn(t, u)
			p := planOf(t, u.leaves(t, w, upRepo, c.keep, "leave-1"))
			stays := strings.Join(saidIn(p, leaveStays), "\n")
			if edited := strings.Contains(stays, "was edited"); edited != (c.text != c.wrote) {
				t.Errorf("the file is said to be edited: %v\n%s", edited, stays)
			}
			if c.say == "" && strings.Contains(stays, says) || !strings.Contains(stays, c.say) {
				t.Errorf("what stays says\n%s\nwant of the package %q", stays, c.say)
			}
			for _, l := range saidIn(p, leaveLines) {
				if strings.Contains(l, "fixture-parent/checkers") || strings.Contains(l, place) {
					t.Errorf("the package is among the lines to take out: %q", l)
				}
			}
		})
	}
}

const (
	leaveJobIn    = ".github/workflows/ci.yml"
	leaveWeekly   = ".github/workflows/gragas-upgrade.yml"
	leaveProgram  = "eslint.config.js"
	leaveSettings = ".golangci.yml"
)

// asksLines is leaver whose tool has its config in file and a command of its own,
// with setting, "" for a tool whose files are built, and mine beside it.
func asksLines(t *testing.T, file, setting string, mine map[string]string, spoil ...string) upProject {
	t.Helper()
	u := leaver(t)
	more := []string{`"warning": false, `, `"warning": false, "config": {"files": ["` + file + `"]}, "wiring": {"run_line": "standin --all"}, `}
	if setting == "" {
		u.spoil = append(u.spoil, more...)
	} else {
		u.spoil = append(more, `"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}`, `"setting": `+setting)
	}
	u.spoil = append(u.spoil, spoil...)
	tiers, ask := coreapi.LoadTiers(embedded(t).Ports().Assets), u.ask
	u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.Tiers = tiers }
	// the project's own files in .gragas/ are another test's
	return u.with(mine).with(map[string]string{upLock: presetHolds(t, u, placedText), leaveChecks: "", "main.go": ""})
}

// asksLeaving is the plan of the leaving of u's project, whose release is on this
// machine where kept says so, once it has run, and what is there then.
func asksLeaving(t *testing.T, u upProject, kept bool) (model.Plan, *porttest.World) {
	t.Helper()
	w := wordedWorld(t, u)
	if kept {
		p := w.Ports()
		want := release.Want{Source: upFrom, Version: "1.0.0", ContentHash: porttest.TreeSum(u.release(t, "1.0.0"))}
		if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, want, nil); err != nil {
			t.Fatal(err)
		}
	}
	ch := u.leaves(t, w, upRepo, false, "leave-1")
	plan := planOf(t, ch)
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the run ended %+v, want done", out)
	}
	return plan, w
}

// initSays is what init prints for u's project before gragas is in it.
func (u upProject) initSays(t *testing.T) model.ProjectWiring {
	t.Helper()
	none := map[string]string{}
	for at := range u.files {
		if strings.HasPrefix(at, ".gragas/") {
			none[at] = ""
		}
	}
	none[pinFile], none[upLock] = "", ""
	w := wordedWorld(t, u.with(none))
	f := coreapi.ProjectInit{Rulebook: "fixture-parent", Source: upFrom, Version: "1.0.0", Parts: []string{"base"},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}}
	plain := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	ask := f.Releasing(t.Context(), w.Ports(), upRepo, coreapi.ProjectWiringAsk{Root: upRepo, Line: plain, Ignore: upState,
		Tiers: u.asked(w).Tiers, Words: coreapi.LoadCIWords(w.Ports().Assets)})
	// the weekly workflow is given for a source that a runner can reach
	ask.Source = "https://example.com/fixture-parent.git"
	out, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// takenOut is files once a person did what each of said asks, by its words alone.
func takenOut(t *testing.T, files map[string]string, said []string) map[string]string {
	t.Helper()
	out := maps.Clone(files)
	without := func(at string, gone func(line string) bool) {
		var b strings.Builder
		for line := range strings.Lines(out[at]) {
			if !gone(line) {
				b.WriteString(line)
			}
		}
		out[at] = b.String()
	}
	for _, line := range said {
		at := ""
		for file := range files {
			if strings.Contains(line, file) && len(file) > len(at) {
				at = file
			}
		}
		what, _, _ := strings.Cut(line, ", in ")
		_, text, _ := strings.Cut(what, ": ")
		if bare, err := strconv.Unquote(text); err == nil {
			text = bare // a value is printed as its file's own form writes it
		}
		_, there := out[at]
		switch {
		case !there: // a file that is not in the project, or went whole
		case strings.Contains(line, "ci: the whole file"):
			delete(out, at)
		case strings.Contains(line, "ci: the whole job gragas in"):
			in := false
			without(at, func(l string) bool {
				if strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   ") {
					in = l == "  gragas:\n"
				}
				return in
			})
		case strings.Contains(line, "each line that names a file of this folder"):
			name := ""
			without(at, func(l string) bool {
				if strings.Contains(l, text) {
					name, _, _ = strings.Cut(strings.TrimPrefix(l, "import "), " ")
					return true
				}
				return name != "" && strings.Contains(line, "each entry of the exported list") && strings.TrimSpace(l) == "..."+name+","
			})
		default:
			without(at, func(l string) bool { return strings.Contains(l, text) })
		}
	}
	if len(said) > 0 && strings.Contains(strings.Join(said, "\n"), "delete a file that then holds nothing of yours") {
		maps.DeleteFunc(out, func(_, text string) bool {
			if strings.HasPrefix(text, "#!") {
				_, text, _ = strings.Cut(text, "\n")
			}
			return strings.TrimSpace(text) == ""
		})
	}
	return out
}

// TestThePrintedLinesTakeAProjectBackToWhatItWas: a TypeScript project and a Go
// one write what init printed into their own files, then leave. The run changes
// none of those files, and doing what its plan prints, line by line, gives each
// back byte for byte as it was before gragas, the workflow init gave whole among
// them. Without the release on this machine it still names gragas's own lines.
// Risk: a project that left still runs gragas in its hook or its CI, which then
// fails on a lock that is not there.
func TestThePrintedLinesTakeAProjectBackToWhatItWas(t *testing.T) {
	t.Parallel()
	const workflow = "on: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make test\n"
	jobOf := func(text string) string { _, job, _ := strings.Cut(text, "\njobs:\n"); return job }
	for name, c := range map[string]struct {
		config, setting string
		mine            map[string]string
		// wired are the same files once the person did what init asks, given
		// the files init prints whole
		wired func(whole map[string]string) map[string]string
		// own are the files that gragas's lines of no tool went into
		own []string
	}{
		"a TypeScript project": {config: leaveProgram, mine: map[string]string{
			"package.json": "{\"name\": \"app\"}\n", "src/a.ts": "export const a = 1;\n", leaveJobIn: workflow, "AGENTS.md": "Be kind.\n",
			".husky/pre-commit": "npm test\n", leaveProgram: "import own from \"./own.js\";\n\nexport default [\n  own,\n];\n",
		}, wired: func(whole map[string]string) map[string]string {
			return map[string]string{
				leaveJobIn: workflow + jobOf(whole[coreapi.OwnWorkflow]) + "      - run: " + namedRun + "\n", "AGENTS.md": "Be kind.\n" + coreapi.PointerLine + "\n",
				".husky/pre-commit": "set -e\nnpm test\nstandin --all\ngragas check\n", ".husky/pre-push": whole[".husky/pre-push"],
				leaveProgram: "import own from \"./own.js\";\nimport gragas from \"./" + placedAt + "\";\n\nexport default [\n  ...gragas,\n  own,\n];\n",
			}
		}, own: []string{leaveJobIn, "AGENTS.md", ".husky/pre-commit", ".husky/pre-push"}},
		"a Go project": {config: leaveSettings, setting: `{"file": "standin.conf", "at": "/extends", "form": "string"}`, mine: map[string]string{
			"go.mod": "module app\n", "a.go": "package a\n", leaveJobIn: workflow, leaveSettings: "version: \"2\"\n",
			"lefthook.yml": "pre-commit:\n  commands:\n    test: {run: go test}\npre-push:\n  commands:\n    test: {run: go test}\n",
		}, wired: func(whole map[string]string) map[string]string {
			return map[string]string{
				coreapi.OwnWorkflow: strings.Replace(whole[coreapi.OwnWorkflow], "<the digest the plan printed>", strings.Repeat("0", 64), 1) + "      - run: standin --all\n",
				leaveWeekly:         whole[leaveWeekly], "AGENTS.md": coreapi.PointerLine + "\n",
				"lefthook.yml": "pre-commit:\n  commands:\n    test: {run: go test}\n    standin: {run: standin --all}\n    gragas: {run: gragas check}\npre-push:\n  commands:\n    test: {run: go test}\n    gragas: {run: gragas check}\n",
				leaveSettings:  "version: \"2\"\nextends: " + placedAt + "\n",
			}
		}, own: []string{coreapi.OwnWorkflow, leaveWeekly, "AGENTS.md", "lefthook.yml"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := asksLines(t, c.config, c.setting, c.mine)
			asks, whole := u.initSays(t), map[string]string{}
			for _, f := range asks.Files {
				whole[f.File] = f.Text
			}
			wired := c.wired(whole)
			for at, text := range wired {
				if len(text) < 20 {
					t.Fatalf("init gave no text of %s: %q", at, text)
				}
			}
			for _, l := range asks.Lines {
				at := l.Place.File
				if at == coreapi.OwnWorkflow && wired[at] == "" {
					at = leaveJobIn // the person put the job beside their own
				}
				if at != "" && !l.Optional && !strings.Contains(wired[at], l.Text) {
					t.Errorf("init asks for %q in %s, and the project of this test has\n%s", l.Text, at, wired[at])
				}
			}
			before := maps.Clone(c.mine)
			after := maps.Clone(before)
			maps.Copy(after, wired)
			for _, kept := range []bool{true, false} {
				p, w := asksLeaving(t, u.with(wired), kept)
				for at := range u.files {
					if _, there := w.File(upRepo, at); there && strings.HasPrefix(at, ".gragas/") {
						t.Errorf("%s is still there", at)
					}
				}
				for at, text := range after {
					if got, _ := w.File(upRepo, at); got != text {
						t.Errorf("the run changed %s to\n%s", at, got)
					}
				}
				said := saidIn(p, leaveLines)
				got := takenOut(t, after, said)
				for at := range after {
					// what a tool asked for is the release's to say
					if !kept && !slices.Contains(c.own, at) {
						continue
					}
					text := got[at]
					if !kept {
						text = strings.NewReplacer("standin --all\n", "", "    standin: {run: standin --all}\n", "").Replace(text)
					}
					_, was := before[at]
					if _, there := got[at]; there != was || text != before[at] {
						t.Errorf("release here %v: with the printed lines taken out %s holds\n%s\nwant\n%s\nof\n%s", kept, at, text, before[at], strings.Join(said, "\n"))
					}
				}
			}
		})
	}
}

// TestLeavingSaysToUnsetTheBaseRef: where the project has no CI file, the base
// ref was set in a shell or in the CI's settings, so the plan says to unset it
// there, and lists it as no line of a file.
// Risk: a person looks in their files for a line that never was in one.
// Planted failure: the line init printed is listed with the others.
func TestLeavingSaysToUnsetTheBaseRef(t *testing.T) {
	t.Parallel()
	u := leaver(t)
	p := planOf(t, u.leaves(t, wordedWorld(t, u), upRepo, false, "leave-1"))
	want := "where you set " + coreapi.BaseRefVar + ", in a shell or in your CI's settings, unset it: it stands in no file gragas knows of"
	if got := baseRefSaid(p); !slices.Equal(got, []string{want}) {
		t.Errorf("of the base ref the plan says\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
}

// TestLeavingAWorkflowSaysNoBaseRefToUnset: where a workflow sets the base ref
// for its step of check, the plan names that step's line in its file, and no
// value set elsewhere.
// Risk: a person looks in their shell for what the workflow holds. Planted
// failure: the plan says to unset it whether a workflow is there or not.
func TestLeavingAWorkflowSaysNoBaseRefToUnset(t *testing.T) {
	t.Parallel()
	const at = ".github/workflows/ci.yml"
	tiers := coreapi.LoadTiers(embedded(t).Ports().Assets)
	u := leaver(t).with(map[string]string{at: "on: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n" +
		"      - run: gragas check --ci\n        env:\n          " + coreapi.BaseRefVar + ": origin/main\n"})
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.Tiers = tiers }
	p := planOf(t, u.leaves(t, wordedWorld(t, u), upRepo, false, "leave-1"))
	leaveSays(t, p, leaveLines, "ci: gragas check --ci, in a line of "+at)
	if got := baseRefSaid(p); len(got) > 0 {
		t.Errorf("of the base ref the plan says\n%s\nwant nothing: the workflow holds it", strings.Join(got, "\n"))
	}
}

// baseRefSaid are the lines to take out that speak of the base ref, but for the
// CI's own line, whose words say where its step takes it from.
func baseRefSaid(p model.Plan) []string {
	return slices.DeleteFunc(slices.Clone(saidIn(p, leaveLines)), func(l string) bool {
		return strings.HasPrefix(l, "ci: ") || !strings.Contains(l, coreapi.BaseRefVar)
	})
}

// TestLeavingNamesWhereCIRunsCheck: a line of check in a job of the person's own
// is named in the file that holds it, a call without the flag too, for a project
// below its repository's root in the workflow at that root, where init gives no
// job whole. A listed name in a workflow's name is hidden.
// Risk: a person looks for the line in a file init would have made, finds none,
// and their CI fails on a lock that is not there.
func TestLeavingNamesWhereCIRunsCheck(t *testing.T) {
	t.Parallel()
	const at = ".github/workflows/" + madeUpName + ".yml"
	job := func(name, step string) string {
		return "on: [push]\njobs:\n  " + name + ":\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas " + step + "\n"
	}
	for name, c := range map[string]struct {
		text, want string
		above      bool
	}{
		"a job of the person's own": {text: job("test", "check --ci"), want: `ci: gragas check --ci, in a line of ` + at},
		"a call without the flag":   {text: job("test", "check"), want: "ci: gragas check, at " + at + ":6"},
		"the job init gives":        {text: job("gragas", "check --ci"), want: "ci: the whole file " + at + ", whose one job, gragas, runs gragas"},
		"below the repository's root": {text: job("gragas", "check --ci\n        working-directory: proj"), above: true,
			want: `ci: gragas check --ci, in a line of ` + at + " at the repository's root"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tiers := coreapi.LoadTiers(embedded(t).Ports().Assets)
			u := leaver(t)
			ask, there := u.ask, map[string]string{at: c.text}
			if c.above {
				u = u.with(map[string]string{".git": ""})
			} else {
				u = u.with(there)
			}
			u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.NamesFile, a.Tiers = "/names", tiers }
			u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				w.SeedOutside("/names", hashOf(madeUpName))
				if c.above {
					w.SeedRepo(w.Seed("/", map[string]string{".git": "gitdir: elsewhere\n", at: c.text}), porttest.Repo{})
				}
			}
			p := planOf(t, u.leaves(t, wordedWorld(t, u), upRepo, false, "leave-1"))
			var ci []string
			for _, l := range saidIn(p, leaveLines) {
				if strings.HasPrefix(l, "ci") {
					ci = append(ci, l)
				}
			}
			if len(ci) != 1 || !strings.HasPrefix(ci[0], c.want) {
				t.Errorf("of CI the plan says\n%s\nwant one line that starts %q", strings.Join(ci, "\n"), c.want)
			}
			for _, s := range p.Sections {
				if got := strings.Join(s.Shown.Lines, "\n"); strings.Contains(got, madeUpName) {
					t.Errorf("%s shows the name:\n%s", s.Title, got)
				}
			}
		})
	}
}
