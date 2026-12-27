package coreapi_test

import (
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
