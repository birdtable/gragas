package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// presetUnder is the change that writes the preset of lint-a under list, its
// plugin's answer with a note, over the file have, "" for none.
func presetUnder(have string) func(t *testing.T, list string) *coreapi.Change {
	return func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		w, root, p := presetPluginWorld(t, true)
		write := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out, err := write(in)
			out.NotDone = []plugin.NotDone{{Rule: "go.errors.1", What: "turn-on", Why: "left out\u202e" + madeUpName}}
			return out, err
		}
		if have != "" {
			if err := w.Ports().Writer.Replace(root, pluginPresetFile, []byte(have)); err != nil {
				t.Fatal(err)
			}
		}
		return bookPresets(t, w, root, list)
	}
}

// bookPresets is the change that writes the presets of the rulebook at root of w
// under list.
func bookPresets(t *testing.T, w *porttest.World, root model.Root, list string) *coreapi.Change {
	t.Helper()
	a := changeAsk(root, "gragas preset")
	if list != "" {
		w.SeedOutside("/names", list)
		a.NamesFile = "/names"
	}
	c, ref, err := coreapi.Preset(t.Context(), w.Ports(), a)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	return c
}

// TestAPresetsPlanHidesAListedName: a preset file's path is masked part by part
// in the plan and in what the run ends on, and a plugin's note before it is
// escaped, with the words around them as they are.
//
// Risk: a plan or its last line says a listed name, or a list changes what a yes
// is given to. Planted: the shown lines made with no mask, a path masked whole,
// a note escaped and then masked, and the last line with no mask.
func TestAPresetsPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	plansUnder(t, presetUnder(""), "lint a", map[string][]string{"Preset files": {"presets/<name>/standin.conf: new"}, "Notes": {`<name> does not do turn-on of go.errors.1: left out\u202e` + madeUpName}})
	plansUnder(t, presetUnder("mine\n"), "lint a", map[string][]string{"Preset files": {"presets/<name>/standin.conf: differs"}})
	plansUnder(t, presetUnder(""), madeUpName, map[string][]string{"Notes": {"lint-a does not do turn-on of go.errors.1: <name>"}})
	unserved := func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		w, root, p := presetPluginWorld(t, true)
		p.Facts.Targets = []plugin.Target{plugin.TargetConfig}
		return bookPresets(t, w, root, list)
	}
	const why = " is not shipped: the tool does not cover that target"
	plansUnder(t, unserved, "lint a", map[string][]string{"Notes": {"go.errors.1: <name> source wrap-errors" + why}})
	plansUnder(t, unserved, "wrap errors", map[string][]string{"Notes": {"go.errors.1: lint-a source <name>" + why}})
	endsWith(t, presetUnder("")(t, otherHash()), "", "wrote "+pluginPresetFile+", which is new")
	endsWith(t, presetUnder("")(t, hashOf("lint a")), "", "wrote presets/<name>/standin.conf, which is new")
	endsWith(t, presetUnder("mine\n")(t, hashOf("lint a")), "", "wrote presets/<name>/standin.conf, which differed")
}

// TestAnUpstreamListsPlanHidesAListedName: the lists preset writes beside the
// presets are masked as they are, in the plan, in its notes and in the last
// line. Risk and planted failure: as there.
func TestAnUpstreamListsPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	of := func(have, start, version string) func(t *testing.T, list string) *coreapi.Change {
		return func(t *testing.T, list string) *coreapi.Change {
			t.Helper()
			files := map[string]string{}
			if have != "" {
				files[listFile] = have
			}
			w, root, reads := upstreamWorld(t, files, full()...)
			w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: version})
			var rep coreapi.PresetReport
			if err := coreapi.ReadUpstreamLists(t.Context(), w.Ports(), root, reads, start, &rep); err != nil {
				t.Fatal(err)
			}
			a := changeAsk(root, "gragas preset")
			if list != "" {
				w.SeedOutside("/names", list)
				a.NamesFile = "/names"
			}
			c, ref, err := coreapi.PresetWithLists(t.Context(), w.Ports(), a, rep)
			if err != nil || ref != nil {
				t.Fatal(ref, err)
			}
			return c
		}
	}
	const old = `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[],"observed":["alpha"]}`
	const list = "book/upstream/<name>"
	first, later := of("", "lint-a", "1.4.0"), of(old, "", "1.4.0")
	plansUnder(t, first, "lint a", map[string][]string{"Upstream lists": {list + ": new", list + ": starts a list of 2 entries, of which no rule covers 2; check reports each of those"}})
	const moved = " 1.0.0, now 1.4.0; 1 entry added: "
	const after = "; 0 entries gone; no rule covers 1 before and 2 after"
	plansUnder(t, later, "lint a", map[string][]string{"Upstream lists": {list + ": differs", list + ": read from <name>" + moved + "zeta" + after}})
	// an entry's name is a plugin's word
	const shown = "book/upstream/lint-a.flat.json"
	plansUnder(t, later, "zeta", map[string][]string{"Upstream lists": {shown + ": differs", shown + ": read from lint-a" + moved + "<name>" + after}})
	plansUnder(t, of(old, "", "0.1.0"), "lint a", map[string][]string{"Upstream lists": {list + ": not read, so kept as it is: <name> is not ready on this machine: a tool or a sandbox level the step needs is missing here: <name> is not here at a version inside >=1.0.0"}})
	endsWith(t, first(t, hashOf("lint a")), "", "wrote presets/<name>/standin.conf, which is new; wrote "+list+", which is new")
	endsWith(t, later(t, hashOf("lint a")), "", "wrote presets/<name>/standin.conf, which is new; wrote "+list+", which differed")
}

// TestPresetInAProjectHidesAListedName: the files a project's lock places are
// said as an upgrade says them, a merge's note before it is escaped. Risk and
// planted failure: as for a rulebook's presets.
func TestPresetInAProjectHidesAListedName(t *testing.T) {
	t.Parallel()
	of := func(t *testing.T, list string) *coreapi.Change {
		t.Helper()
		u := underList(movedPlaces(t, map[string]string{"1.3.0": placedText, "1.4.0": placedText}, placedText, placedText, ownText), list)
		w, _, ask := u.world(t)
		joins(w, rootOf(t, w)).OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out := builtConf(releaseAndOwn(in))
			out.NotDone = []plugin.NotDone{{Rule: "go.r1", What: "turn-on", Why: "mine is weaker\x1b[2J"}}
			return out, nil
		}
		p := w.Ports()
		want := release.Want{Source: upFrom, Version: u.pin, ContentHash: porttest.TreeSum(u.release(t, u.pin))}
		if _, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, releasesCache, want, nil); err != nil {
			t.Fatal(err)
		}
		ask.Releases.Fetch = false
		c, r, err := coreapi.PresetProject(t.Context(), p, model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-1"}, upRepo, pinFile, ask)
		if err != nil || r != nil {
			t.Fatalf("refused %v, err %v; want the change", r, err)
		}
		return c
	}
	const title = "files the release places"
	plansUnder(t, of, "standin", map[string][]string{title: {
		".gragas/presets/<name>/<name>: replaced by the release's, for <name>, with .gragas/presets/<name>/project.json merged in",
		`<name> can't do turn-on of go.r1: mine is weaker\x1b[2J`,
	}})
	plansUnder(t, of, "weaker 2 j", map[string][]string{title: {
		".gragas/presets/standin/standin.conf: replaced by the release's, for standin, with .gragas/presets/standin/project.json merged in",
		"standin can't do turn-on of go.r1: mine is <name>",
	}})
}

// TestAPlanIsNotMadeUnderAListThatCannotBeRead: waive, baseline, withdraw,
// preset and preset in a project end not ready, before a plan, where the names
// list holds a line that is no pattern and where its read fails.
// Risk: a plan that says what an unread list would hide, or a run that ends
// failed. Planted: the unread list taken for none, and the error of its read
// given back as it is.
func TestAPlanIsNotMadeUnderAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	const unread = "(\n"
	p, la := ledgerIn(t, unread, ledgerFiles("in"))
	ask := model.ChangeAsk{Command: "gragas", Applies: "gragas --apply", Who: testWho, Run: "run-1"}
	w, root, _ := presetPluginWorld(t, true)
	w.SeedOutside("/names", unread)
	book := changeAsk(root, "gragas preset")
	book.NamesFile = "/names"
	for name, made := range map[string]func(of func(port.Ports) port.Ports) (*coreapi.Change, *model.Refusal, error){
		"waive": func(of func(port.Ports) port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return waiving(t, of(p), la.Project)
		},
		"baseline": func(of func(port.Ports) port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.Baseline(t.Context(), of(p), ask, la, model.CountReport{Dir: reportsRoot, Name: "r.txt"})
		},
		"withdraw": func(of func(port.Ports) port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.Withdraw(t.Context(), of(w.Ports()), book, withdrawReq("1.0.0"))
		},
		"preset": func(of func(port.Ports) port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.Preset(t.Context(), of(w.Ports()), book)
		},
		"preset in a project": func(of func(port.Ports) port.Ports) (*coreapi.Change, *model.Refusal, error) {
			return coreapi.PresetProject(t.Context(), of(p), ask, upRepo, pinFile, la.Project)
		},
	} {
		for list, of := range map[string]func(port.Ports) port.Ports{
			"a line that is no pattern": func(p port.Ports) port.Ports { return p },
			"a read that fails":         func(p port.Ports) port.Ports { p.Owned = failingOwned{p.Owned}; return p },
		} {
			c, r, err := made(of)
			if c != nil || r != nil || !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(coreapi.Reason(err), "the names file") || strings.Contains(coreapi.Reason(err), madeUpName) {
				t.Errorf("%s, %s: change %v, refusal %v, err %v; want not ready, for the list", name, list, c != nil, r, err)
			}
		}
	}
}
