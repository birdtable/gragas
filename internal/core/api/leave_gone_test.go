package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const putBack = "recorded lines of yours that are no longer in your files, to put back by hand"

// goneRecordLine is a line of the record of weaker lines in file.
func goneRecordLine(kind, file, rule, text string) string {
	return `{"file":"` + file + `","folder":"","format":1,"kind":"` + kind + `","rule":"` + rule + `","text":"` + text + `","theirs":"\"off\"","tool":"standin"}` + "\n"
}

// TestLeavingPrintsARecordedLineThatWasTakenOut: leave prints each line the
// record holds, as weaker or as gone, whose text is not in its file now, with
// the file, and none that is there.
// Risk: a person who took a line out for a rule does not get it back.
func TestLeavingPrintsARecordedLineThatWasTakenOut(t *testing.T) {
	t.Parallel()
	const own, a = "own.conf", "base.errors.9"
	weaker, goneRow := goneRecordLine("weaker", own, a, "a off"), goneRecordLine("weaker-gone", own, a, "a off")
	value := `{"file":"` + own + `","folder":"","format":1,"kind":"weaker-value-gone","rule":"base.errors.9","theirs":"\"warn\"","tool":"standin"}` + "\n"
	inWeb := strings.Replace(weaker, `"folder":""`, `"folder":"web"`, 1)
	heldValue := strings.Replace(value, "weaker-value-gone", "weaker-value", 1)
	for name, c := range map[string]struct {
		record string
		files  map[string]string
		want   []string
	}{
		"taken out, no write since":            {record: weaker, files: map[string]string{own: "b\n"}, want: []string{`own.conf: "a off"`}},
		"taken out, then written":              {record: goneRow, files: map[string]string{own: "b\n"}, want: []string{`own.conf: "a off"`}},
		"put back":                             {record: weaker, files: map[string]string{own: "  a off\r\n"}},
		"put back after a write":               {record: goneRow, files: map[string]string{own: "a off\n"}},
		"two equal, one taken out":             {record: weaker + weaker, files: map[string]string{own: "a off\n"}, want: []string{`own.conf: "a off"`}},
		"one held, one kept as gone":           {record: weaker + goneRow, files: map[string]string{own: "a off\n"}, want: []string{`own.conf: "a off"`}},
		"one held, one gone of another folder": {record: weaker + strings.Replace(goneRow, `"folder":""`, `"folder":"web"`, 1), files: map[string]string{own: "a off\n"}, want: []string{`own.conf: "a off"`}},
		"held everywhere, taken out": {record: strings.Replace(strings.Replace(weaker, `"folder":"",`, "", 1), `{"file"`, `{"everywhere":true,"file"`, 1), files: map[string]string{own: "b\n"},
			want: []string{`own.conf, everywhere: "a off"`}},
		"one line weaker than two rules":  {record: weaker + goneRecordLine("weaker", own, "base.errors.8", "a off"), files: map[string]string{own: "a off\n"}},
		"taken out, weaker than two":      {record: weaker + goneRecordLine("weaker", own, "base.errors.8", "a off"), files: map[string]string{own: "b\n"}, want: []string{`own.conf: "a off"`}},
		"one line in two folders":         {record: weaker + inWeb, files: map[string]string{own: "a off\n"}},
		"taken out, in two folders":       {record: weaker + inWeb, files: map[string]string{own: "b\n"}, want: []string{`own.conf: "a off"`}},
		"a value over several lines":      {record: goneRecordLine("weaker", own, a, "a: [ b ]"), files: map[string]string{own: "a: [\n  b\n]\n"}},
		"a value over several, taken out": {record: goneRecordLine("weaker", own, a, "a: [ b ]"), files: map[string]string{own: "a: [\n]\n"}, want: []string{`own.conf: "a: [ b ]"`}},
		"a file that is gone":             {record: weaker, want: []string{`own.conf, which is gone: "a off"`}},
		"a value of a config that is code": {record: value, files: map[string]string{own: "x\n"},
			want: []string{`own.conf: the value "\"warn\"" was recorded and is gone, and gragas can't tell whether it is back`}},
		"a value still recorded": {record: heldValue, files: map[string]string{own: "x\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{recordFile: standinRow + c.record}
			maps.Copy(files, c.files)
			u := leaver(t).with(files)
			p := planOf(t, u.leaves(t, upWorld(t, u), upRepo, false, "leave-1"))
			if got := saidIn(p, putBack); !slices.Equal(got, c.want) {
				t.Errorf("leave says %q, want %q", got, c.want)
			}
		})
	}
	t.Run("a record that does not read", func(t *testing.T) {
		t.Parallel()
		u := leaver(t).with(map[string]string{recordFile: standinRow + weaker + "x\n"})
		p := planOf(t, u.leaves(t, upWorld(t, u), upRepo, false, "leave-1"))
		if got := saidIn(p, putBack); got != nil {
			t.Errorf("leave says %q of a record it cannot read", got)
		}
	})
	t.Run("a listed name", func(t *testing.T) {
		t.Parallel()
		u := leaver(t).with(map[string]string{recordFile: standinRow + goneRecordLine("weaker", own, a, madeUpName+" off")})
		ask := u.ask
		u.ask = func(a *coreapi.ProjectAsk) { ask(a); a.NamesFile = "/names" }
		u.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedOutside("/names", hashOf(madeUpName))
		}
		seen := false
		for _, s := range planOf(t, u.leaves(t, upWorld(t, u), upRepo, false, "leave-1")).Sections {
			if s.Title != putBack {
				continue
			}
			seen = true
			if got := strings.Join(s.Shown.Lines, "\n"); strings.Contains(got, madeUpName) {
				t.Errorf("%s shows the name:\n%s", s.Title, got)
			}
		}
		if !seen {
			t.Error("the line is not said")
		}
	})
	t.Run("a project below the repository's root", func(t *testing.T) {
		t.Parallel()
		u := leaver(t)
		below := maps.Clone(u.files)
		// the record's paths are from the repository's root
		below[recordFile] = standinRow + goneRecordLine("weaker", "svc/own.conf", a, "a off") + goneRecordLine("weaker", "svc/held.conf", a, "c off")
		below["held.conf"] = "c off\n"
		below[recordFile] += `{"file":"svc/code.conf","folder":"svc","format":1,"kind":"weaker-value-gone","rule":"base.errors.9","theirs":"\"warn\"","tool":"standin"}` + "\n"
		files := map[string]string{}
		for at, text := range below {
			files["svc/"+at] = text
		}
		u.files = files
		w := upWorld(t, u)
		w.SeedRepo(w.Seed(upRepo+"/svc", below), porttest.Repo{Bases: noBaseRef()})
		p := planOf(t, u.leaves(t, w, upRepo+"/svc", false, "leave-1"))
		if got, want := saidIn(p, putBack), []string{`own.conf, which is gone: "a off"`, `code.conf: the value "\"warn\"" was recorded and is gone, and gragas can't tell whether it is back`}; !slices.Equal(got, want) {
			t.Errorf("leave says %q, want %q", got, want)
		}
	})
}

// TestAWriteOfTheRecordKeepsTheLinesThatAreGone: a write by init or upgrade
// keeps a recorded line that is gone, holds it while it stays gone, and forgets
// it once it sees it back.
// Risk: the write that drops a recorded line forgets what it said.
func TestAWriteOfTheRecordKeepsTheLinesThatAreGone(t *testing.T) {
	t.Parallel()
	gone := standinRow + strings.Replace(strings.TrimPrefix(recordedOff, standinRow), `"weaker"`, `"weaker-gone"`, 1)
	const forgets = "forgets lines it kept as gone that are back (1)"
	for _, command := range []string{"init", "upgrade"} {
		for name, c := range map[string]struct {
			own, record, want string
			forgets           bool
		}{
			"taken out":  {own: "b on\n", record: recordedOff, want: gone},
			"stays gone": {own: "b on\n", record: gone, want: gone},
			"put back":   {own: ownThree, record: gone, want: standinRow, forgets: true},
		} {
			t.Run(command+", "+name, func(t *testing.T) {
				t.Parallel()
				got := placers()[command](t, map[string]string{ownAt: c.own, weakerFile: c.record}, comparingBound)
				if have, _ := got.w.File(got.root, weakerFile); have != c.want {
					t.Errorf("%s %s: the record holds %q, want %q", got.word, got.why, have, c.want)
				}
				said := slices.ContainsFunc(got.plan.Sections, func(s model.Section) bool {
					return strings.Contains(strings.Join(s.Lines, "\n"), forgets)
				})
				for _, c := range got.plan.Delta.Changes {
					said = said || strings.Contains(c.After, forgets)
				}
				if said != c.forgets {
					t.Errorf("the plan says it forgets the line: %v, want %v: %+v", said, c.forgets, got.plan)
				}
			})
		}
	}
}

// TestLeavingAProjectInAFolderReadsWhatInitRecorded: init run in svc/ of a
// repository names its record's files from the repository's root, so leave says
// nothing of a recorded line that is still there, prints one that was taken out,
// and a second init keeps the record as it is.
// Risk: a line that is still in its file is said to be gone, and then kept so.
func TestLeavingAProjectInAFolderReadsWhatInitRecorded(t *testing.T) {
	t.Parallel()
	const dir = upRepo + "/svc"
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	repo := w.Seed(upRepo, map[string]string{".git": "gitdir: elsewhere\n", "svc/" + ownAt: ownThree})
	root := w.Seed(dir, map[string]string{ownAt: ownThree})
	w.SeedRepo(repo, porttest.Repo{Bases: noBaseRef()})
	w.SeedRepo(root, porttest.Repo{Bases: noBaseRef()})
	p := comparingBound(w, root)
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	initiates := func() {
		t.Helper()
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("init ended %+v (%s), want done", out, said(out.Refusal))
		}
	}
	u := leaver(t)
	leaveSaid := func(run string) []string {
		t.Helper()
		return saidIn(planOf(t, u.leaves(t, w, dir, false, run)), putBack)
	}

	initiates()
	recorded, _ := w.File(root, weakerFile)
	if !strings.Contains(recorded, `"everywhere":true,"file":"svc/`+ownAt+`","format":1,"kind":"weaker"`) {
		t.Errorf("the record holds %q, want its file named from the repository's root", recorded)
	}
	if got := leaveSaid("leave-1"); got != nil {
		t.Errorf("with the line there leave says %q", got)
	}
	initiates()
	if have, _ := w.File(root, weakerFile); have != recorded {
		t.Errorf("after a second init the record holds %q, want %q", have, recorded)
	}
	// a comparison that stops naming a line leaves it to its file
	every := p.OnCompare
	p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		out, err := every(in)
		out.Lines = []plugin.CompareLine{}
		return out, err
	}
	initiates()
	if have, _ := w.File(root, weakerFile); strings.Contains(have, "weaker") {
		t.Errorf("with the line in its file the record holds %q, want it gone from it", have)
	}
	p.OnCompare = every
	write(t, w, root, weakerFile, recorded)
	write(t, w, repo, "svc/"+ownAt, "b on\n")
	write(t, w, root, ownAt, "b on\n")
	if got, want := leaveSaid("leave-2"), []string{ownAt + `, everywhere: "a off"`}; !slices.Equal(got, want) {
		t.Errorf("taken out, leave says %q, want %q", got, want)
	}
}

// TestInitThatCannotTellItsFolderWritesNoRecord: where the repository around the
// folder cannot be looked for, init writes no record and says why.
// Risk: a record whose files are named from the wrong folder.
func TestInitThatCannotTellItsFolderWritesNoRecord(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	root := w.Seed("/repo/svc", map[string]string{ownAt: ownThree})
	comparingBound(w, root)
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	p := w.Ports()
	p.Tree = blind{p.Tree}
	ch, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "c", Applies: "c --apply", Who: "w"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	shown, _ := ch.Preview(t.Context())
	if got := saidIn(shown.Plan, "The record of your weaker lines is not written"); len(got) != 1 {
		t.Errorf("the plan says %q of the record, want one reason", got)
	}
	ch.Apply(t.Context(), "")
	if have, there := w.File(root, weakerFile); there {
		t.Errorf("init wrote the record %q", have)
	}
}
