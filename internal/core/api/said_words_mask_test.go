package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// anchored is a list that holds madeUpName as a line that finds it alone.
const anchored = "^" + madeUpName + "$\n"

// TestANotesWordIsHiddenByAnAnchoredLine: why a plugin's build left something
// undone, and why
// a tool's list was not read, are asked for word by word, so a line that finds
// the name and no more hides it in the middle of a sentence.
// Risk: a list line that finds nothing in a whole note. Planted: each asked for
// whole.
func TestANotesWordIsHiddenByAnAnchoredLine(t *testing.T) {
	t.Parallel()
	u := movedPlaces(t, map[string]string{"1.3.0": placedText, "1.4.0": placedText}, placedText, placedText, ownText)
	plant := u.plant
	u.plant = func(t *testing.T, w *porttest.World, p *porttest.StandinPlugin) {
		t.Helper()
		plant(t, w, p)
		built := joins(w, rootOf(t, w))
		build := built.OnBuild
		built.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out, err := build(in)
			out.NotDone = []plugin.NotDone{{Rule: "go.a", What: "enforce", Folders: []string{}, Why: "mine is weaker\x1b[2J"}}
			return out, err
		}
	}
	_, said := upSaid(t, underList(u, "^mine$\n"))
	if want := `standin can't do enforce of go.a: <name> is weaker\x1b[2J`; !slices.Contains(said[project.UpgradePlaced], want) {
		t.Errorf("a build's words are said as %q, want %q", said[project.UpgradePlaced], want)
	}
	w, root, reads := upstreamWorld(t, map[string]string{listFile: `{"version":2,"tool":"lint-a","tool_version":"1.0.0","sets":[],"observed":["alpha"]}`}, full()...)
	w.SeedTool("lint-a", model.Found{Path: "/tools/lint-a", Version: "0.1.0"})
	var rep coreapi.PresetReport
	if err := coreapi.ReadUpstreamLists(t.Context(), w.Ports(), root, reads, "", &rep); err != nil {
		t.Fatal(err)
	}
	got, _ := answerUnder(t, rep, "", "^lint-a$\n")
	if len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "<name> is not ready on this machine") {
		t.Errorf("why the list was not read is said as %q", got.Notes)
	}
}

// TestAReleasesRefusalHidesAListedName: why a release is refused is asked for
// word by word, and a name beside a character that is escaped, in the path of a
// checker's file, is one of the words. A folder that is named and not shown
// hides the version in its sentence.
// Risk: the owner's own names read from a refusal. Planted: the refusals as they
// were made, the path quoted, and the folder asked for as a path alone.
func TestAReleasesRefusalHidesAListedName(t *testing.T) {
	t.Parallel()
	for at, files := range map[string][]model.File{
		`the path "a \n <name>": `:     {{Path: "a\n" + madeUpName}},
		`two files at a \u202e <name>`: {{Path: "a\u202e" + madeUpName}, {Path: "a\u202e" + madeUpName}},
	} {
		_, err := release.CodeDigest(files)
		if err == nil {
			t.Fatalf("control: %q is not refused", at)
		}
		plan := coreapi.ReleasePlan{Refused: []model.BundleRefusal{{Subject: "checkers/" + madeUpName, Why: err.Error()}}}
		for _, list := range []string{anchored, hashOf(madeUpName)} {
			got := releaseUnder(t, plan, "/out", list).Plan.Refused[0]
			if got.Subject != "checkers/<name>" || strings.Contains(got.Why, madeUpName) || !strings.Contains(got.Why, at) {
				t.Errorf("under %q the refusal is %+v, want %q", list, got, at)
			}
		}
		if plan.Refused[0].Subject != "checkers/"+madeUpName {
			t.Error("the plan's own refusal is masked")
		}
	}
	if got := releaseUnder(t, coreapi.ReleasePlan{}, "1.2.0 in the folder of releases", "^1\\.2\\.0$\n").Folder; got != "<name> in the folder of releases" {
		t.Errorf("a folder that is not shown is said as %q", got)
	}
}

// TestWhyAToolIsLeftOutHidesAListedName: a package's name that is no path and a
// version that is installed are said with what is escaped apart, so a name in
// one is found. Risk: a name an escape is joined to. Planted: each quoted, and
// each escaped with nothing around it.
func TestWhyAToolIsLeftOutHidesAListedName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ pin, installed, want string }{
		"a package's name":     {"../\u202e" + madeUpName + "@1.0.0", "2.5.0", `the install line pins "../ \u202e <name>"`},
		"an installed version": {"lint-a@2.5.0", "2.4.0\u202e" + madeUpName, `lint-a is pinned at 2.5.0 and 2.4.0 \u202e <name> is below`},
	} {
		pw := linkedWorld(t, map[string]string{"lint-a": c.installed}, true)
		pw.standin.Facts.Wiring = &plugin.Wiring{Install: []string{"npm", "install", c.pin}}
		got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, list := range []string{anchored, hashOf(madeUpName)} {
			w := porttest.NewWorld(t)
			w.SeedOutside("/names", list)
			say, err := coreapi.MaskSentences(w.Ports().Owned, "/names")
			if err != nil {
				t.Fatal(err)
			}
			if said := say(got.Missing["lint-a"]); !strings.Contains(said, c.want) || strings.Contains(said, madeUpName) {
				t.Errorf("%s, under %q: %s, want %s", name, list, said, c.want)
			}
		}
	}
}

// TestAToolThatIsRefusedIsSaidWithoutItsLogin: why prove left a tool out is in
// its answer without a login the tool's version or its install line holds.
//
// Risk: the answer goes to the screen and to the document as it is.
func TestAToolThatIsRefusedIsSaidWithoutItsLogin(t *testing.T) {
	t.Parallel()
	const login = "someone:zq12pw@host.example/r"
	for name, c := range map[string]struct{ pin, installed string }{
		"an installed version": {"lint-a@2.5.0", "2.4.0 " + login},
		"a package's name":     {"../ " + login + " @1.0.0", "2.5.0"},
	} {
		pw := linkedWorld(t, map[string]string{"lint-a": c.installed}, true)
		pw.standin.Facts.Wiring = &plugin.Wiring{Install: []string{"npm", "install", c.pin}}
		got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if said := got.Missing["lint-a"]; strings.Contains(said, "zq12pw") || !strings.Contains(said, "it may hold a login") {
			t.Errorf("%s: %q", name, said)
		}
	}
}
