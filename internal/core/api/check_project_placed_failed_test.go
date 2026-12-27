package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// buildsAs is a placed project with a line of its own that turns a rule off,
// whose plugin's build answers what change makes of the right answer.
func buildsAs(links map[string]string, change func(plugin.BuildResponse) (plugin.BuildResponse, error)) placedProject {
	return placedProject{own: "a off\n", links: links, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		build := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			got, err := build(in)
			if err != nil {
				return got, err
			}
			return change(got)
		}
		return p
	}}
}

// TestCheckComparesTheOwnFileThoughALinesFileIsALink: check prints no line, so
// a link where a build's line goes costs no comparison. Planted failure: the
// link ends the tool's check, and the run ends done with a rule turned off.
func TestCheckComparesTheOwnFileThoughALinesFileIsALink(t *testing.T) {
	t.Parallel()
	got, _, err := buildsAs(map[string]string{"app.cfg": "a.json"}, func(got plugin.BuildResponse) (plugin.BuildResponse, error) {
		got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: ".gragas/presets/standin/standin.conf"}}
		return got, nil
	}).check(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Own) != 1 || got.Own[0].Word != model.OwnWeaker || got.Word() != model.Findings {
		t.Errorf("%s, the project's own %+v, want one weaker line:\n%s\n%+v", got.Word(), got.Own, placedSaid(got), got.NotChecked)
	}
}

// TestCheckNamesABuiltFileThatWasNeverPlaced: a tool that builds, in a project
// whose lock holds no placed file and that keeps no presets folder, has its
// file named as not there. Planted failure: nothing read, and nothing said.
func TestCheckNamesABuiltFileThatWasNeverPlaced(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{bare: true, gone: true}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if said := placedSaid(got); !strings.Contains(said, "the placed file "+placedAt+" is not there") || got.Word() != model.Findings {
		t.Errorf("%s: %q\n%+v", got.Word(), said, got.NotChecked)
	}
}

// TestACheckWhoseBuildFailsDoesNotEndDone: where a tool's build fails, the
// project's own file was compared with nothing, so the row names the tool and
// check ends not ready. Planted failure: a row of no tool, which ends nothing.
func TestACheckWhoseBuildFailsDoesNotEndDone(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(plugin.BuildResponse) (plugin.BuildResponse, error){
		"the plugin fails": func(got plugin.BuildResponse) (plugin.BuildResponse, error) {
			return got, errors.New("the module trapped")
		},
		"an answer that is refused": func(got plugin.BuildResponse) (plugin.BuildResponse, error) {
			got.Lines = []plugin.AddLine{{File: "app.cfg", At: "/extends", Form: plugin.LineFormString, Target: "nowhere"}}
			return got, nil
		},
		"a placed file left out": func(got plugin.BuildResponse) (plugin.BuildResponse, error) {
			got.Files = []plugin.BuiltFile{}
			return got, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// the tool has a rule here and a config that is read, so no other
			// check ends the run for it
			c := buildsAs(nil, change)
			c.bundle = boundStandin(t)
			install := c.install
			c.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := install(w, root)
				readsTheProject(p, "package.json", "standin.conf") // and the file the build writes
				return p
			}
			got, _, err := c.check(t)
			if err != nil {
				t.Fatal(err)
			}
			named := got.Unjudged()
			if got.Word() != model.NotReady || len(named) != 1 || named[0].Tool != "standin" || !strings.Contains(named[0].Msg, "were not held") {
				t.Errorf("%s, want not ready by the row of the build:\n%+v", got.Word(), got.NotChecked)
			}
			if !slices.Contains(got.Unread, "go.errors.9") || got.NotJudged() == 0 {
				t.Errorf("not judged = %d %v, want the tool's must rule", got.NotJudged(), got.Unread)
			}
		})
	}
}

// TestAnOwnFileCheckCannotCompareDoesNotEndDone: where the compare fails, the
// project's lines were held to nothing, so the row names the tool. Planted
// failure: a row of no tool.
func TestAnOwnFileCheckCannotCompareDoesNotEndDone(t *testing.T) {
	t.Parallel()
	built := buildsAs(nil, func(got plugin.BuildResponse) (plugin.BuildResponse, error) { return got, nil })
	built.bundle = boundStandin(t)
	install := built.install
	built.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := install(w, root)
		readsTheProject(p, "package.json", "standin.conf") // and the file the build writes
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{}, errors.New("the module trapped")
		}
		return p
	}
	got, _, err := built.check(t)
	if err != nil {
		t.Fatal(err)
	}
	named := slices.ContainsFunc(got.Unjudged(), func(n model.NotChecked) bool {
		return n.Tool == "standin" && strings.Contains(n.Msg, "were not held")
	})
	if got.Word() != model.NotReady || !named || !slices.Contains(got.Unread, "go.errors.9") {
		t.Errorf("%s, unread %v, want not ready by a row of the tool:\n%+v", got.Word(), got.Unread, got.NotChecked)
	}
}
