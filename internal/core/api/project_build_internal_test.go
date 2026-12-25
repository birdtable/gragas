package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// answered is a stand-in whose build answers one of each thing an answer holds.
type answered struct{ port.Plugin }

func (answered) Manifest() plugin.Tool {
	return plugin.Tool{Tool: "standin", ToolVersions: ">=1.0.0", Provides: []plugin.Op{plugin.OpBuild},
		Build: &plugin.ManifestBuild{Names: []string{"*.json"}, Requires: []plugin.RequiredPackage{{Name: "needed"}}}}
}

func (answered) Build(context.Context, plugin.BuildRequest) (plugin.BuildResponse, error) {
	return plugin.BuildResponse{
		Files: []plugin.BuiltFile{{Path: "built.json", Text: "{}\n", Role: plugin.RoleBuilt},
			{Path: "shown.json", Text: "{}\n", Role: plugin.RoleShown}},
		Requires: []plugin.Requirement{{Name: "needed", Rules: []string{"go.a.1"}}},
		Lines:    []plugin.AddLine{{File: "tool.yml", At: "extends", Target: "built.json"}},
		NotDone:  []plugin.NotDone{{Rule: "go.b.1", What: "the value"}},
	}, nil
}

// TestNothingOfABuildsAnswerIsDroppedInSilence. Risk: a plugin asks for a
// package or a line, the plan says nothing of it, and the rule never runs.
func TestNothingOfABuildsAnswerIsDroppedInSilence(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
	var to toPlace
	if err := o.buildTool(t.Context(), answered{}, projectBooked{book: model.Book{}}, &to); err != nil {
		t.Fatal(err)
	}
	if len(to.files) != 1 || to.files[0].Name != "built.json" {
		t.Errorf("the plan places %+v, want the built file alone", to.files)
	}
	for _, want := range []string{"shown.json", "needed", "tool.yml", "go.b.1"} {
		if !slices.ContainsFunc(to.notes, func(n string) bool { return strings.Contains(n, want) }) {
			t.Errorf("no note names %s: %q", want, to.notes)
		}
	}
}
