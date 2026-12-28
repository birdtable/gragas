package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// extendsAlone is a wiring of a tool that extends and names no file to place:
// what it places is what its build answers.
const extendsAlone = `"delivery": "extend", "extends": true`

const (
	builtAt   = ".gragas/presets/standin/standin.conf"
	builtWeb  = ".gragas/presets/standin/web/standin.conf"
	builtText = "built for the project\n"
	webText   = "built for web\n"
)

// buildsAlone gives a manifest a build that reads no file of the release, as
// the one of a tool that extends does.
func buildsAlone() []string {
	return []string{`"provides": ["entries"]`, `"provides": ["entries", "build"], "build": {"names": ["standin.conf"], "inputs": [], "mark": false}`}
}

// extendingWorld is placingWorld of a release whose standin extends, names no
// place and builds one file for the project and one in a package's folder.
func extendingWorld(t *testing.T) (*porttest.World, model.Root, *porttest.StandinPlugin, func(t *testing.T, last ...**coreapi.Change) coreapi.Outcome) {
	t.Helper()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", extendsAlone, buildsAlone()...)
	w, _, f := placingWorld(t, tree)
	// a project with a package of its own in web
	root := w.Seed("proj", map[string]string{"web/.gragas/manifest.json": jsonLine("format: 1\nparts: [base]\n")})
	f.Files = coreapi.ProjectNames{Lock: ".gragas/lock.json", Manifest: ".gragas/manifest.json"}
	hosted(w, root)
	p := servedBy(w, root, "standin", "1.0.0", "standin")
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{}}
	p.Facts.Provides = append(p.Facts.Provides, plugin.OpBuild)
	p.Facts.Extends = true
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{
			{Path: "standin.conf", Text: builtText, Role: plugin.RoleBuilt},
			{Path: "web/standin.conf", Text: webText, Role: plugin.RoleBuilt, Folder: "web"},
		}}, nil
	}
	return w, root, p, func(t *testing.T, last ...**coreapi.Change) coreapi.Outcome {
		t.Helper()
		change := newProjectInit(t, w, root, f, true)
		for _, l := range last {
			*l = change
		}
		return change.Apply(t.Context(), "")
	}
}

// TestProjectInitPlacesWhatAnExtendingToolBuilds: a tool that extends and
// names no file to place is built, and each file built lies under its folder,
// the one of a package's folder too, with its digest in the lock. Planted
// failure: a tool without a place passed over, so the line a person adds names
// nothing.
func TestProjectInitPlacesWhatAnExtendingToolBuilds(t *testing.T) {
	t.Parallel()
	w, root, p, initialise := extendingWorld(t)
	out := initialise(t)
	if out.Word != model.Done {
		t.Fatalf("outcome = %+v, %+v", out, out.Refusal)
	}
	if !slices.Contains(p.Calls(), plugin.OpBuild) {
		t.Error("the tool's plugin was not asked to build")
	}
	held := lockTools(t, w, root)
	for at, want := range map[string]string{builtAt: builtText, builtWeb: webText} {
		if got, ok := w.File(root, at); !ok || got != want {
			t.Errorf("%s holds %q, %v; want the built bytes", at, got, ok)
		}
		if held[at] == "" {
			t.Errorf("the lock holds %v, want %s in it", held, at)
		}
		if text := placedLines(out.Plan); !strings.Contains(text, at+": placed, for standin") {
			t.Errorf("the plan does not name %s:\n%s", at, text)
		}
	}
}

// TestABuiltLineIsSaidAsAnsweredAndNotThroughALink: the line of a package's
// file is said for that file as the plugin names it, and a file reached through
// a link is refused, since the line's path would be read from another folder.
func TestABuiltLineIsSaidAsAnsweredAndNotThroughALink(t *testing.T) {
	t.Parallel()
	const target = "../.gragas/presets/standin/web/standin.conf"
	for _, linked := range []bool{false, true} {
		w, root, p, initialise := extendingWorld(t)
		build := p.OnBuild
		p.OnBuild = func(rq plugin.BuildRequest) (plugin.BuildResponse, error) {
			got, err := build(rq)
			got.Lines = []plugin.AddLine{{Folder: "web", File: "web/app.cfg", At: "/extends", Form: plugin.LineFormString, Target: target}}
			return got, err
		}
		if linked {
			w.Link(root, "web/app.cfg", "../elsewhere.cfg")
		}
		var change *coreapi.Change
		out := initialise(t, &change)
		said := ""
		if out.Word == model.Done {
			said = fmt.Sprint(change.OneWayIn(model.ProjectWiring{}).Lines)
		}
		switch {
		case !linked && (out.Word != model.Done || !strings.Contains(said, target) || !strings.Contains(said, "web/app.cfg") || strings.Contains(said, "web/web/")):
			t.Errorf("%s: %s\n%s", out.Word, out.Cause, said)
		case linked && (out.Word == model.Done || !strings.Contains(fmt.Sprint(out.Cause), "reached through")):
			t.Errorf("through a link: %s, %s", out.Word, out.Cause)
		}
	}
}

// TestAToolWhoseBuildAnswersALineHasNoSettingLineBesideIt: a tool is wired one
// way. Where its build answers a line the setting's line is not said, and where
// it answers none it is; every other line stays. Planted failure: both lines,
// which name two places for one key.
func TestAToolWhoseBuildAnswersALineHasNoSettingLineBesideIt(t *testing.T) {
	t.Parallel()
	said := model.ProjectWiring{Lines: []model.WiringLine{
		{Kind: model.WiringInstall, Tool: "standin", Text: "install"},
		{Kind: model.WiringSetting, Tool: "standin", Text: "its own"},
		{Kind: model.WiringSetting, Tool: "other", Text: "another's"},
	}}
	for _, answers := range []bool{true, false} {
		_, _, p, initialise := extendingWorld(t)
		build := p.OnBuild
		p.OnBuild = func(rq plugin.BuildRequest) (plugin.BuildResponse, error) {
			got, err := build(rq)
			if answers {
				got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: ".gragas/presets/standin/standin.conf"}}
			}
			return got, err
		}
		var change *coreapi.Change
		if out := initialise(t, &change); out.Word != model.Done {
			t.Fatalf("outcome = %+v, %+v", out, out.Refusal)
		}
		var got []string
		for _, l := range change.OneWayIn(said).Lines {
			got = append(got, l.Text)
		}
		want := []string{"install", "its own", "another's"}
		if answers {
			// the line the build asks for stands in the setting's place
			want = []string{".gragas/presets/standin/standin.conf", "install", "another's"}
		}
		if !slices.Equal(got, want) || len(said.Lines) != 3 || said.Lines[1].Text != "its own" {
			t.Errorf("answers %v: said %q, want %q", answers, got, want)
		}
	}
}
