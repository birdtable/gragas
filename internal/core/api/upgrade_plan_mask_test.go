package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// underList is u's project run under the names list list, "" for none.
func underList(u upProject, list string) upProject {
	if list == "" {
		return u
	}
	plant, ask := u.plant, u.ask
	u.plant = func(t *testing.T, w *porttest.World, pl *porttest.StandinPlugin) {
		t.Helper()
		w.SeedOutside("/names", list)
		if plant != nil {
			plant(t, w, pl)
		}
	}
	u.ask = func(a *coreapi.ProjectAsk) {
		a.NamesFile = "/names"
		if ask != nil {
			ask(a)
		}
	}
	return u
}

// upSaid is the plan of u's upgrade, and its sections as a screen says them,
// by title, each of which has a line for each of the true ones.
func upSaid(t *testing.T, u upProject) (model.Plan, map[string][]string) {
	t.Helper()
	_, p, r, err := upgraded(t, u)
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", r, err)
	}
	said := map[string][]string{}
	for _, s := range p.Sections {
		if s.Shown == nil {
			t.Errorf("the section %q has no shown form", s.Title)
			continue
		}
		if s.Shown.Title != s.Title || len(s.Shown.Lines) != len(s.Lines) {
			t.Errorf("%q with %d lines is shown as %q with %d", s.Title, len(s.Lines), s.Shown.Title, len(s.Shown.Lines))
		}
		said[s.Title] = s.Shown.Lines
	}
	return p, said
}

// TestAnUpgradesPlanHidesAListedName: the words an upgrade's plan takes from
// the project, the release and the merging plugin are masked in what a screen
// says, a path part by part and a word before it is escaped, and the words
// around them stand. The plan is the same one under every list.
//
// Risk: a plan says a listed name, or a list changes what a yes is given to.
// Planted: the shown lines made with no mask, a path masked whole, a word
// escaped and then masked, and the plan made from masked words.
func TestAnUpgradesPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	waived := threeWaivers()
	waived.Waivers[0].Path = "internal/" + madeUpName + "/a.go"
	placed := func() upProject {
		return movedPlaces(t, map[string]string{"1.3.0": placedText, "1.4.0": placedText + "more\n"}, placedText+ownText, placedText+ownText, ownText)
	}
	// noted is placed with a build that says it can't do a rule, in words
	// that hold the listed one and an escape.
	noted := func() upProject {
		u := placed()
		plant := u.plant
		u.plant = func(t *testing.T, w *porttest.World, s *porttest.StandinPlugin) {
			t.Helper()
			plant(t, w, s)
			p := joins(w, rootOf(t, w))
			p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				out := builtConf(releaseAndOwn(in))
				out.NotDone = []plugin.NotDone{{Rule: "go.r1", What: "turn-on", Why: "mine is weaker\x1b[2J"}}
				return out, nil
			}
		}
		return u
	}
	named := upMoved(t, waiversText(t, threeWaivers()))
	named.ask = func(a *coreapi.ProjectAsk) { a.Files.State = ".gragas/" + madeUpName + ".json" }
	entry := strings.Replace(logOf("3.0", "1.4.0", "1.2.0"), "It is held tighter.", `It follows \u202e`+madeUpName+".", 1)
	for name, c := range map[string]struct {
		u     upProject
		word  string // the listed one
		title string
		want  []string // lines of the section title
	}{
		"the rulebook": {upMoved(t, waiversText(t, threeWaivers())), "fixture parent", project.UpgradeChanges,
			[]string{"the lock moves from release 1.0.0 to 1.2.0 of <name>: a minor release"}},
		"a rule": {upMoved(t, waiversText(t, threeWaivers())), "errors", project.UpgradeRekeyed, []string{
			"waiver w-1 of <name> for internal/legacy: redundant, and closed: <name> is retired in 1.2.0",
			"waiver w-2 of <name> for internal/legacy: redundant, and closed: <name> is replaced by <name> in 1.2.0",
		}},
		"a waiver's path": {upMoved(t, waiversText(t, waived)), madeUpName, project.UpgradeRekeyed,
			[]string{"waiver w-1 of std.errors.2 for internal/<name>/a.go: redundant, and closed: std.errors.2 is retired in 1.2.0"}},
		"a changelog's word": {upLogged(entry), madeUpName, project.UpgradeActions,
			[]string{"rule:go.r140.1: tightened in 1.4.0; <name>; to do: run check"}},
		"a file the yes writes": {named, madeUpName, project.UpgradeWritten,
			[]string{".gragas/<name>: what the source withdraws, as read today"}},
		"a placed file": {placed(), "standin", project.UpgradePlaced,
			[]string{".gragas/presets/<name>/<name>: replaced by the release's, for <name>, with .gragas/presets/<name>/project.json merged in"}},
		"what a build can't do": {noted(), "weaker", project.UpgradePlaced,
			[]string{`standin can't do turn-on of go.r1: mine is <name>`}},
		"what a build can't do, around an escape": {noted(), "weaker 2 j", project.UpgradePlaced,
			[]string{`standin can't do turn-on of go.r1: mine is <name>`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bare, _ := upSaid(t, c.u)
			for list, under := range map[string]string{"no list": "", "a list": hashOf(c.word), "another list": otherHash()} {
				p, said := upSaid(t, underList(c.u, under))
				if p.Digest != bare.Digest || len(p.Sections) != len(bare.Sections) {
					t.Errorf("%s: the plan is another one: %s and %s", list, p.Digest, bare.Digest)
				}
				for i, s := range p.Sections {
					if s.Title != bare.Sections[i].Title || !slices.Equal(s.Lines, bare.Sections[i].Lines) {
						t.Errorf("%s: the plan holds %q, want %q", list, s.Lines, bare.Sections[i].Lines)
					}
					if under != hashOf(c.word) && !slices.Equal(said[s.Title], s.Lines) {
						t.Errorf("%s: %q is shown as %q", list, s.Lines, said[s.Title])
					}
				}
				if under != hashOf(c.word) {
					continue
				}
				names, err := format.ParseNames([]byte(under))
				if err != nil {
					t.Fatal(err)
				}
				for title, lines := range said {
					for _, line := range lines {
						if names.Find(line) != "" {
							t.Errorf("%q says the name: %s", title, line)
						}
					}
				}
				for _, want := range c.want {
					if !slices.Contains(said[c.title], want) {
						t.Errorf("%q does not say\n%s\nit says\n%s", c.title, want, strings.Join(said[c.title], "\n"))
					}
				}
			}
		})
	}
}

// TestAnUpgradeEndsWithNoListedName: what an upgrade says once it is applied
// names the rulebook as the list lets it be named. Risk: the last line says
// the name the plan hid. Planted: the closing words made from the plan's input.
func TestAnUpgradeEndsWithNoListedName(t *testing.T) {
	t.Parallel()
	for list, want := range map[string]string{
		noList:                   "the project is at release 1.2.0 of fixture-parent",
		hashOf("fixture parent"): "the project is at release 1.2.0 of <name>",
	} {
		u := underList(upMoved(t, waiversText(t, threeWaivers())), list)
		u.run = "up-1"
		ch := planned(t, upWorld(t, u), u)
		if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("the upgrade ended %q (%v)", out.Word, out.Cause)
		}
		if what, next := ch.Closing(); what != want || next != "gragas check" {
			t.Errorf("closing = %q, next %q; want %q", what, next, want)
		}
	}
}

// TestNothingToUpgradeSaysNoListedName: an upgrade with nothing to do says so
// with the project's own words masked, each before it is escaped, and is still
// one with nothing to do.
//
// Risk: the one line such a run prints says the name. Planted: the line made
// once, with no mask, at each of the three places.
func TestNothingToUpgradeSaysNoListedName(t *testing.T) {
	t.Parallel()
	all := []string{"1.0.0", "1.2.0"}
	folder := `{"format":1,"rulebook":"fixture-parent","source":"` + madeUpName + `/book","tags":["part:base"]}` + "\n"
	out := "format: 1\nwithdrawn:\n  - {release: 1.2.0, reason: \"held by\\n" + madeUpName + "\", date: 2026-11-20}\n"
	for name, c := range map[string]struct {
		u                upProject
		word, held, said string
	}{
		"a pin that names a folder": {upProject{lists: all, pin: "1.2.0", lock: "1.2.0", files: map[string]string{pinFile: folder}}, madeUpName,
			pinFile + " names the rulebook's folder " + madeUpName + "/book, read as it stands: there is no release to upgrade",
			pinFile + " names the rulebook's folder <name>/book, read as it stands: there is no release to upgrade"},
		"none newer": {upProject{lists: all, pin: "1.2.0", lock: "1.2.0"}, "fixture parent",
			upLock + " holds release 1.2.0 of fixture-parent, and its source lists none newer that is not withdrawn: nothing to upgrade",
			upLock + " holds release 1.2.0 of <name>, and its source lists none newer that is not withdrawn: nothing to upgrade"},
		"the reason of a withdrawal": {upProject{lists: all, pin: "1.2.0", lock: "1.2.0", withdrawn: out}, madeUpName,
			upLock + ` holds release 1.2.0 of fixture-parent, and its source lists none newer that is not withdrawn: nothing to upgrade; release 1.2.0 is withdrawn, "held by\n` + madeUpName + `"`,
			upLock + " holds release 1.2.0 of fixture-parent, and its source lists none newer that is not withdrawn: nothing to upgrade; release 1.2.0 is withdrawn, \"<name>\""},
		"given the lock's": {upProject{lists: all, pin: "1.0.0", lock: "1.0.0", given: "1.0.0"}, "fixture parent",
			upLock + " holds release 1.0.0 of fixture-parent, given on the command: nothing to upgrade; the source lists release 1.2.0, newer than 1.0.0",
			upLock + " holds release 1.0.0 of <name>, given on the command: nothing to upgrade; the source lists release 1.2.0, newer than 1.0.0"},
		"installed at the lock's": {upProject{lists: all, pin: "1.0.0", lock: "1.0.0", installed: "1.0.0"}, "example",
			upLock + " holds release 1.0.0 of fixture-parent, installed at " + installedAt + ": nothing to upgrade; the source lists release 1.2.0, newer than 1.0.0",
			upLock + " holds release 1.0.0 of fixture-parent, installed at node_modules/<name>/rulebook: nothing to upgrade; the source lists release 1.2.0, newer than 1.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for list, want := range map[string]string{noList: c.held, otherHash(): c.held, hashOf(c.word): c.said} {
				_, _, r, err := upgraded(t, underList(c.u, list))
				if r != nil || !errors.Is(err, coreapi.ErrNothingToUpgrade) {
					t.Fatalf("got %+v, %v; want nothing to upgrade", r, err)
				}
				if err.Error() != want {
					t.Errorf("under %q says\n%s\nwant\n%s", list, err, want)
				}
			}
		})
	}
}

// TestAnUpgradeIsNotPlannedUnderAListThatCannotBeRead: an upgrade ends on the
// list's fault alone, before a plan is made and before it says there is nothing
// to do.
//
// Risk: a plan made with nothing hidden. Planted: the fault dropped.
func TestAnUpgradeIsNotPlannedUnderAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	for name, u := range map[string]upProject{
		"a move":     upMoved(t, waiversText(t, threeWaivers())),
		"none newer": {lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0"},
	} {
		w := upWorld(t, underList(u, "(\n"))
		ch, r, err := upgradeIn(t, w, underList(u, "(\n"))
		if ch != nil || r != nil || err == nil || errors.Is(err, coreapi.ErrNothingToUpgrade) || !strings.Contains(err.Error(), "the names file") {
			t.Errorf("%s: got %v, %v; want the list's fault", name, r, err)
		}
		if n := len(w.Writes); n != 0 {
			t.Errorf("%s: the run wrote %d files", name, n)
		}
	}
}
