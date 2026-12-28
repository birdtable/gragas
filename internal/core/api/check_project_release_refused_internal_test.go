package coreapi

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckHandsAPluginNoChangedInputAndEndsRefused. Risk: check gives a
// plugin bytes the release's list does not hold, or passes over them.
func TestCheckHandsAPluginNoChangedInputAndEndsRefused(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{"README": "x\n"})
	at := presetsDir + "/standin/more.json"
	held := release.Fetched{Root: w.Seed("/release", map[string]string{at: "changed\n"}),
		List: release.List{Files: []release.Entry{{Path: at, Digest: digest.Hex([]byte("listed\n"))}}}}
	asked := 0
	pl := reading{asked: &asked}

	_, err := completedPreset(t.Context(), w.Ports().Tree, held, model.Book{}, pl, nil)
	if _, ok := errors.AsType[*release.Refused](err); !ok {
		t.Errorf("completing the preset: %v, want the release refused", err)
	}

	c := placedCheck{tree: w.Ports().Tree, l: project.Loaded{Root: root},
		from: toPlace{files: []project.PlaceFile{{Tool: "standin", Name: "built.json"}}}, in: projectBooked{release: held}}
	c.ask.Plugins.Plugins, c.ask.Plugins.Root = installed{pl: pl}, root
	_, err = c.tool(t.Context(), "standin")
	if _, ok := errors.AsType[*release.Refused](err); !ok {
		t.Errorf("check of the placed file: %v, want the release refused", err)
	}
	if ref, ok := AsRefusal(err); !ok || ref.Word() != model.Refused {
		t.Errorf("check of the placed file ends on %v, want %s", err, model.Refused)
	}
	if asked != 0 {
		t.Errorf("the plugin was asked to build %d times, want none", asked)
	}
}

// reading is a plugin whose build reads one input of the release.
type reading struct {
	openedBuild
	asked *int
}

func (r reading) Manifest() plugin.Tool {
	m := r.openedBuild.Manifest()
	m.Build.Inputs = []string{"more.json"}
	return m
}

func (r reading) Build(context.Context, plugin.BuildRequest) (plugin.BuildResponse, error) {
	*r.asked++
	return plugin.BuildResponse{}, nil
}
