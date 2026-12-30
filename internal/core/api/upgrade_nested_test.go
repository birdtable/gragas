package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	nestWeb  = "apps/web"
	nestDocs = "docs"
	leftSaid = "Projects left alone"
)

// heldAt is the pin and the lock of a project at release version of u's source.
func heldAt(t *testing.T, u upProject, version string) map[string]string {
	t.Helper()
	r := u.release(t, version)
	return map[string]string{pinFile: upPin(version), upLock: upLockOf(version, porttest.TreeSum(r), r)}
}

// nesting is u with a project of its own in each folder of nested, whose files
// are that folder's. The run finds them in the folders, as with no git index.
func (u upProject) nesting(nested map[string]map[string]string) upProject {
	u.files = maps.Clone(u.files)
	if u.files == nil {
		u.files = map[string]string{}
	}
	for dir, files := range nested {
		maps.Copy(u.files, below(dir, files))
	}
	ask := u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		if ask != nil {
			ask(a)
		}
		a.OpenHistory = nil
	}
	return u
}

// behind is a project at 1.0.0 whose source lists 1.2.0 too.
func behind() upProject {
	return upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0"}
}

// twoBehind is behind with a project at 1.0.0 in two folders below it.
func twoBehind(t *testing.T) upProject {
	t.Helper()
	u := behind()
	return u.nesting(map[string]map[string]string{nestWeb: heldAt(t, u, "1.0.0"), nestDocs: heldAt(t, u, "1.0.0")})
}

// holdsRelease fails the test unless the project in dir is at version with
// lines lines in its history. One with a line was moved there from 1.0.0, and
// its lock says so.
func holdsRelease(t *testing.T, w *porttest.World, dir, version string, lines int) {
	t.Helper()
	in := func(p string) string {
		if dir != "" {
			p = dir + "/" + p
		}
		text, _ := w.File(upRepo, p)
		return text
	}
	if pin := in(pinFile); pin != upPin(version) {
		t.Errorf("the pin in %q is\n%s\nwant release %s", dir, pin, version)
	}
	r := upRelease(t, version)
	want := upLockOf(version, porttest.TreeSum(r), r)
	if lines > 0 {
		want = upgradedLock("1.0.0", version, porttest.TreeSum(r), r)
	}
	if lock := in(upLock); lock != want {
		t.Errorf("the lock in %q is\n%s\nwant\n%s", dir, lock, want)
	}
	h := in(format.ProjectHistoryFile)
	if strings.Count(h, "\n") != lines || strings.Count(h, `"entity":"release:fixture-parent@`+version+`"`) != lines {
		t.Errorf("the history in %q is\n%s\nwant %d lines of release %s", dir, h, lines, version)
	}
}

// TestAnUpgradeMovesTheNestedProjectsInOnePlan: two nested projects on the same
// rulebook and source move with the project they are in, in one plan that names
// each folder; one yes writes each project's pin, lock and history line, and a
// second run has nothing to upgrade.
//
// Risk: a nested project stays behind in silence, or one moves with no record
// of its own.
func TestAnUpgradeMovesTheNestedProjectsInOnePlan(t *testing.T) {
	t.Parallel()
	u := twoBehind(t)
	w, plan, r, err := upgraded(t, u)
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", r, err)
	}
	if len(w.Writes) != 0 {
		t.Errorf("the plan wrote %q", w.Writes)
	}
	if len(plan.Further) != 2 {
		t.Errorf("the plan has %d further histories, want one a nested project", len(plan.Further))
	}
	for _, dir := range []string{nestWeb, nestDocs} {
		title := dir + ": " + changesTitle(t, plan)
		if said := sectionOf(plan, title); !strings.HasPrefix(said, "the lock moves from release 1.0.0 to 1.2.0 of fixture-parent") {
			t.Errorf("the section %q is %q, want the move", title, said)
		}
		want := model.Change{Entity: "lock in " + dir, Field: "release", Before: "1.0.0", After: "1.2.0"}
		if !hasChange(plan.Delta, want) {
			t.Errorf("the delta is %+v, want %+v in it", plan.Delta.Changes, want)
		}
	}
	ch := planned(t, w, u)
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	for _, dir := range []string{"", nestWeb, nestDocs} {
		holdsRelease(t, w, dir, "1.2.0", 1)
	}
	if what, next := ch.Closing(); what != "the project and the nested one in apps/web and the one in docs are at release 1.2.0 of fixture-parent" || next != "gragas check" {
		t.Errorf("the run closes on %q and %q", what, next)
	}
	_, r, err = upgradeIn(t, w, u)
	if r != nil || err == nil || !strings.Contains(err.Error(), "nothing to upgrade") ||
		!strings.Contains(err.Error(), "nested projects left alone: apps/web: it is at release 1.2.0 already; docs: it is at release 1.2.0 already") {
		t.Errorf("a second upgrade = %+v, %v; want nothing to upgrade, naming both", r, err)
	}
}

// changesTitle is the title of the plan's first section.
func changesTitle(t *testing.T, p model.Plan) string {
	t.Helper()
	changesOf(t, p)
	return p.Sections[0].Title
}

// hasChange says whether d holds want.
func hasChange(d model.Delta, want model.Change) bool {
	return slices.Contains(d.Changes, want)
}

// TestAnUpgradeNamesTheNestedProjectsItLeavesAlone: a nested project that
// follows something else, or has nothing to move, keeps every byte, and the plan
// and the applied run name it with why. A source is never said.
//
// Risk: a project is moved to a rulebook it never chose, or is left and nobody
// is told.
func TestAnUpgradeNamesTheNestedProjectsItLeavesAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(t *testing.T, u upProject, files map[string]string)
		why    string
	}{
		"another source": {func(_ *testing.T, _ upProject, f map[string]string) {
			f[pinFile] = strings.Replace(f[pinFile], upFrom, "/elsewhere", 1)
		}, "its pin names another source"},
		"another rulebook": {func(_ *testing.T, _ upProject, f map[string]string) {
			f[pinFile] = strings.Replace(f[pinFile], "fixture-parent", "other-book", 1)
		}, "its pin names another rulebook, other-book"},
		"a folder as it stands": {func(_ *testing.T, _ upProject, f map[string]string) {
			f[pinFile] = strings.Replace(strings.Replace(f[pinFile], ",\n      \"version\": \"1.0.0\"", "", 1), upFrom, "book", 1)
			delete(f, upLock)
		}, "its pin names a folder, read as it stands"},
		"the old form":            {func(_ *testing.T, _ upProject, f map[string]string) { f[pinFile] = oldNestedPin }, "has no rulebooks member"},
		"a pin of a format alone": {func(_ *testing.T, _ upProject, f map[string]string) { f[pinFile] = "{\"format\":1}\n" }, pinFile},
		"no lock":                 {func(_ *testing.T, _ upProject, f map[string]string) { delete(f, upLock) }, "it has no lock"},
		"a lock that does not read": {func(_ *testing.T, _ upProject, f map[string]string) {
			f[upLock] = "{\n"
		}, upLock},
		"at the target": {func(t *testing.T, u upProject, f map[string]string) {
			t.Helper()
			maps.Copy(f, heldAt(t, u, "1.2.0"))
		}, "it is at release 1.2.0 already"},
		"newer than the target": {func(t *testing.T, u upProject, f map[string]string) {
			t.Helper()
			maps.Copy(f, heldAt(t, u, "1.10.0"))
		}, "it is at release 1.10.0, newer than 1.2.0"},
		"a repository of its own": {func(_ *testing.T, _ upProject, f map[string]string) {
			f[".git"] = "gitdir: elsewhere\n"
		}, "it is in a repository of its own"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := behind()
			files := heldAt(t, u, "1.0.0")
			c.change(t, u, files)
			u = u.nesting(map[string]map[string]string{nestWeb: files})
			w := upWorld(t, u)
			if files[".git"] != "" {
				w.Seed(upRepo+"/"+nestWeb, files)
			}
			ch := planned(t, w, u)
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("the upgrade ended %+v, want done", out)
			}
			said := sectionOf(out.Plan, leftSaid)
			if !strings.HasPrefix(said, nestWeb+": ") || !strings.Contains(said, c.why) || strings.Contains(said, "\n") || strings.Contains(said, "/elsewhere") {
				t.Errorf("the plan says of what it leaves %q, want %q of %s alone", said, c.why, nestWeb)
			}
			if notes := strings.Join(ch.Notes(), "\n"); !strings.Contains(notes, "left alone: "+said) {
				t.Errorf("the applied run's notes are %q, want %q", notes, said)
			}
			for p, data := range files {
				if have, _ := w.File(upRepo, nestWeb+"/"+p); have != data {
					t.Errorf("%s of the project left alone is now\n%s", p, have)
				}
			}
			holdsRelease(t, w, "", "1.2.0", 1)
		})
	}
}

// TestARefusalInANestedProjectStopsTheWholeUpgrade: a nested project the
// upgrade may not move ends the run before a file of any project is written, and
// the refusal names its folder.
//
// Risk: half of one plan is written, or the person looks for the fault in the
// wrong project.
func TestARefusalInANestedProjectStopsTheWholeUpgrade(t *testing.T) {
	t.Parallel()
	u := behind()
	bad := heldAt(t, u, "1.0.0")
	// release 1.2.0 with bytes its source does not hold
	r := u.release(t, "1.2.0")
	bad[upLock] = upLockOf("1.2.0", "t2:"+strings.Repeat("0", 64), r)
	bad[pinFile] = upPin("1.2.0")
	u = u.nesting(map[string]map[string]string{nestWeb: heldAt(t, u, "1.0.0"), nestDocs: bad})
	w := upWorld(t, u)
	ch, ref, err := upgradeIn(t, w, u)
	if ch != nil {
		t.Fatalf("got a change, want the refusal of the project in %s", nestDocs)
	}
	why := said(ref)
	if err != nil {
		why = allSaid(err)
	}
	if !strings.Contains(why, nestDocs+": ") || !strings.Contains(why, "in the folder "+nestDocs) || strings.Contains(why, nestWeb) {
		t.Errorf("the run says %q, want the project in %s named", why, nestDocs)
	}
	if len(w.Writes) != 0 {
		t.Errorf("the refused run wrote %q", w.Writes)
	}
}

// TestAnUpgradeMovesANestedProjectThatIsBehindAlone: with the project at its
// target already, the plan is of the nested one behind it, and says that the
// project itself stays.
//
// Risk: a nested project that was left once can never catch up.
func TestAnUpgradeMovesANestedProjectThatIsBehindAlone(t *testing.T) {
	t.Parallel()
	u := behind()
	u.pin, u.lock = "1.2.0", "1.2.0"
	u = u.nesting(map[string]map[string]string{nestWeb: heldAt(t, u, "1.0.0")})
	w := upWorld(t, u)
	before := upFiles(w)
	ch := planned(t, w, u)
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	if said := sectionOf(out.Plan, leftSaid); said != "this project: it is at release 1.2.0 already" {
		t.Errorf("the plan says of what it leaves %q", said)
	}
	holdsRelease(t, w, nestWeb, "1.2.0", 1)
	if after := upFiles(w); !maps.Equal(after, before) {
		t.Errorf("the project's own files are now %q, want %q", after, before)
	}
	if what, _ := ch.Closing(); what != "the nested project in apps/web is at release 1.2.0 of fixture-parent" {
		t.Errorf("the run closes on %q", what)
	}
}

// TestAnUpgradeInANestedProjectMovesItAndWhatIsBelow: run in a nested project,
// the upgrade moves that one and those below it, and leaves the one it is in and
// its neighbours, unnamed.
//
// Risk: a run in one folder writes the project above it.
func TestAnUpgradeInANestedProjectMovesItAndWhatIsBelow(t *testing.T) {
	t.Parallel()
	const deep = nestWeb + "/admin"
	u := twoBehind(t)
	u = u.nesting(map[string]map[string]string{deep: heldAt(t, u, "1.0.0")})
	w := upWorld(t, u)
	ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(),
		model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
		coreapi.UpgradeAsk{Start: upRepo + "/" + nestWeb, PinFile: pinFile, Project: u.asked(w)})
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a change", r, err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	holdsRelease(t, w, nestWeb, "1.2.0", 1)
	holdsRelease(t, w, deep, "1.2.0", 1)
	holdsRelease(t, w, "", "1.0.0", 0)
	holdsRelease(t, w, nestDocs, "1.0.0", 0)
}

// TestAnUpgradeHidesAListedNameOfANestedProject: under a names list the folder
// of a nested project and the rulebook another follows are shown with <name>,
// and the plan's own lines keep the true words.
//
// Risk: a listed name reaches the screen through a project below.
func TestAnUpgradeHidesAListedNameOfANestedProject(t *testing.T) {
	t.Parallel()
	u := behind()
	other := heldAt(t, u, "1.0.0")
	other[pinFile] = strings.Replace(other[pinFile], "fixture-parent", "zorbquux", 1)
	u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
	u = u.nesting(map[string]map[string]string{"zorbquux": heldAt(t, u, "1.0.0"), nestDocs: other})
	w := upWorld(t, u)
	w.SeedOutside("/names", "^zorbquux$\n")
	ch := planned(t, w, u)
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	var shown []string
	for _, s := range out.Plan.Sections {
		if s.Shown != nil {
			s = *s.Shown
		}
		shown = append(append(shown, s.Title), s.Lines...)
	}
	what, _ := ch.Closing()
	shown = append(append(shown, what), ch.Notes()...)
	if all := strings.Join(shown, "\n"); strings.Contains(all, "zorbquux") || !strings.Contains(all, "<name>: ") ||
		!strings.Contains(all, "docs: its pin names another rulebook, <name>") || !strings.Contains(what, "the nested one in <name>") {
		t.Errorf("the run shows\n%s", all)
	}
}

// TestAPublisherGivenIsTheYesOfANestedProject: with the project at its target,
// a --publisher is the yes of a nested project that is behind, whether the
// release is named or not, and is refused with the release named where none is.
//
// Risk: the yes a nested project needs can be given by no command at its root.
func TestAPublisherGivenIsTheYesOfANestedProject(t *testing.T) {
	t.Parallel()
	birch := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	for name, c := range map[string]struct {
		late bool
		to   string
	}{
		"one behind":                     {true, ""},
		"one behind, the release named":  {true, "1.2.0"},
		"none behind, the release named": {false, "1.2.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := codeMove{now: []bookCheck{birch}}.project(t)
			was := map[string]string{pinFile: u.files[pinFile], upLock: u.files[upLock]}
			now := withChecks(t, upRelease(t, "1.2.0"), birch)
			u.files = map[string]string{pinFile: pinTaking(upPin("1.2.0"), "birch"), upLock: upLockOf("1.2.0", porttest.TreeSum(now), now)}
			if c.late {
				u = u.nesting(map[string]map[string]string{nestWeb: was})
			}
			w := upWorld(t, u)
			ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(),
				model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
				coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Version: c.to, Publishers: []string{"birch"}, Project: u.asked(w)})
			if !c.late {
				if ch != nil || err != nil || !strings.Contains(said(r), "so the upgrade records no yes") {
					t.Fatalf("got %s, %v; want the publisher refused", said(r), err)
				}
				return
			}
			if r != nil || err != nil {
				t.Fatalf("got %s, %v; want a change", said(r), err)
			}
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the upgrade ended %+v, want done", out)
			}
			if pin, _ := w.File(upRepo, nestWeb+"/"+pinFile); !strings.Contains(pin, "\"publishers\": [\n        \"birch\"\n      ]") {
				t.Errorf("the nested pin is\n%s\nwant the publisher birch in it", pin)
			}
		})
	}
}

// placingBelow is a project whose release 1.1.0 places a file and whose nested
// project web keeps the settings own, each with the plugin that compares
// installed in its own folder, and how often the nested one's was asked.
func placingBelow(t *testing.T, files map[string]string, own string) (*porttest.World, upProject, *atomic.Int32) {
	t.Helper()
	asked := &atomic.Int32{}
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.1.0": placedText}, spoil: mergesOwn(), files: files}
	web := heldAt(t, u, "1.0.0")
	web[ownAt] = own
	u = u.nesting(map[string]map[string]string{nestWeb: web})
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		comparingBound(w, rootOf(t, w))
		in, err := w.Ports().Tree.OpenIn(rootOf(t, w), nestWeb)
		if err != nil {
			t.Fatal(err)
		}
		web := comparingBound(w, in)
		compare := web.OnCompare
		web.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			asked.Add(1)
			return compare(in)
		}
		approvesShipped(w, u.release(t, "1.1.0"))
	}
	return upWorld(t, u), u, asked
}

// TestTheWeakerLinesOfANestedProjectAreListedAndNotAsked: the plan lists the
// weaker lines of both projects under one title, each by its own file, and a
// person is asked about the project's own alone; the nested project's plugin is
// the one installed in its folder.
//
// Risk: an answer about a nested project's line is written to the pin of the one
// above it, or its weaker line is passed over in silence.
func TestTheWeakerLinesOfANestedProjectAreListedAndNotAsked(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
		open  int
	}{
		"both weaker":       {map[string]string{ownAt: ownThree}, []string{ownAt, nestWeb + "/" + ownAt}, 1},
		"the nested weaker": {nil, []string{nestWeb + "/" + ownAt}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, u, asked := placingBelow(t, c.files, ownThree)
			ch := planned(t, w, u)
			open := asksAfterThePlan(t, ch)
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("the upgrade ended %+v, want done", out)
			}
			lines := weakerSaid(out.Plan)
			if len(lines) != len(c.want) {
				t.Fatalf("the plan lists %q, want one line of each of %q", lines, c.want)
			}
			for i, at := range c.want {
				if !strings.HasPrefix(lines[i], at+":1: ") {
					t.Errorf("line %d of the plan is %q, want the one of %s", i, lines[i], at)
				}
			}
			if asked.Load() == 0 {
				t.Error("the plugin installed in the nested project's folder was not asked")
			}
			if len(open) != c.open {
				t.Errorf("asked about %+v, want %d lines", open, c.open)
			}
			if have, _ := w.File(upRepo, nestWeb+"/"+placedAt); have == "" {
				t.Error("the nested project has no placed file")
			}
		})
	}
}

// TestTheLinesToAddOfANestedProjectNameItsFolder: the lines the new release
// asks for are given for each project that moves, a nested one's with its
// folder and the file there, or none for git's own hooks, and the releases named are those the lines came between.
//
// Risk: a person adds a nested project's line to the files of the one above.
func TestTheLinesToAddOfANestedProjectNameItsFolder(t *testing.T) {
	t.Parallel()
	const in = ", in the folder " + nestWeb
	for name, c := range map[string]struct {
		outer, web, from string
		here, there      int
		hook             string
	}{
		"both from one release":     {"1.0.0", "1.0.0", "1.0.0", 3, 3, ""},
		"each from its own release": {"1.0.0", "1.1.0", "the release each project was at", 3, 3, ""},
		"the nested one alone":      {"1.2.0", "1.0.0", "1.0.0", 0, 3, ""},
		"a hook file of its own":    {"1.0.0", "1.0.0", "1.0.0", 3, 3, ".husky/pre-commit"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asks := shipsWired(t, "golangci-lint", "standin.conf", runs("{tool} ./..."))
			u := upProject{lists: []string{"1.0.0", "1.1.0", "1.2.0"}, pin: c.outer, ships: func(files map[string]string) {
				if strings.Contains(files["package.json"], `"version":"1.2.0"`) {
					asks(files)
				}
			}}
			std := func(files map[string]string) map[string]string {
				files[pinFile] = strings.Replace(files[pinFile], "part:base", "part:std", 1)
				return files
			}
			u.files = std(heldAt(t, u, c.outer))
			web, goes := std(heldAt(t, u, c.web)), ""
			if c.hook != "" {
				web[c.hook], goes = "true\n", nestWeb+"/"+c.hook
			}
			u = u.nesting(map[string]map[string]string{nestWeb: web})
			got, _ := movedBy(t, u)
			here, there, hooks := 0, 0, 0
			for _, l := range got.New {
				if !strings.HasSuffix(l.Where, in) {
					here++
					continue
				}
				there++
				if l.Tier != "" {
					hooks++
				}
				if l.Tier != "" && (l.Place.File != goes || (l.Place.Unknown == "") != (goes != "")) {
					t.Errorf("the line %q goes in %q (%s), want %q: git's hooks are no nested project's", l.Text, l.Place.File, l.Place.Unknown, goes)
				}
			}
			if hooks == 0 {
				t.Error("no line of the nested project is a hook's")
			}
			if here != c.here || there != c.there || got.From != c.from || got.To != "1.2.0" {
				t.Errorf("%d lines of the project and %d of the nested one from %q to %q, want %d and %d from %q", here, there, got.From, got.To, c.here, c.there, c.from)
			}
		})
	}
}

// TestANestedLocksFirstGragasRowIsNoted: a run given the sums of gragas writes
// its row in the nested project's lock too, and says that the check there names
// what its CI lacks, since the plan says it of the project's own CI alone.
//
// Risk: the nested project's CI is red after the upgrade with no word of it.
func TestANestedLocksFirstGragasRowIsNoted(t *testing.T) {
	t.Parallel()
	u := behind()
	u = u.nesting(map[string]map[string]string{nestWeb: heldAt(t, u, "1.0.0")})
	tiers, ask := coreapi.LoadTiers(embedded(t).Ports().Assets), u.ask
	u.ask = func(a *coreapi.ProjectAsk) {
		ask(a)
		a.Tiers = tiers
	}
	w := wordedWorld(t, u)
	ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(),
		model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Checksums: fourSums(), Build: "v9.0.0", Project: u.asked(w)})
	if r != nil || err != nil {
		t.Fatalf("got %s, %v; want a change", said(r), err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the upgrade ended %+v, want done", out)
	}
	if lock, _ := w.File(upRepo, nestWeb+"/"+upLock); !strings.Contains(lock, `"version":"9.0.0"`) {
		t.Errorf("the nested lock has no gragas row:\n%s", lock)
	}
	if notes := strings.Join(ch.Notes(), "\n"); !strings.Contains(notes, "apps/web: its lock gets its first gragas row") {
		t.Errorf("the notes are %q, want one on the CI of %s", notes, nestWeb)
	}
}
