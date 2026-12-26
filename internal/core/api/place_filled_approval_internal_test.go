package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// noneOpened is a release's plugins of which none may be asked for: a call of it
// is a fault of the test it is in.
type noneOpened struct {
	port.Plugins
	t *testing.T
}

func (u noneOpened) List(context.Context, string) ([]model.PluginRef, error) {
	u.t.Error("the plugins were listed to be opened")
	return nil, nil
}

func (u noneOpened) Open(_ context.Context, _ string, ref model.PluginRef) (port.Plugin, error) {
	u.t.Errorf("the plugin %s was opened", ref.Name)
	return nil, context.Canceled
}

// TestNoPluginBuildsBeforeTheReleaseIsApproved: with a plugin of the release
// not approved none is opened. Every file a plugin would build is left out and
// named, and the plan can't be applied.
//
// Risk: a plugin nobody approved runs for a plan; a file is written as the
// release holds it, without what the project's packages give it. Planted: the
// approval looked at after the plugins are chosen.
func TestNoPluginBuildsBeforeTheReleaseIsApproved(t *testing.T) {
	t.Parallel()
	files := []project.PlaceFile{{Tool: "standin", Name: "standin.json"}, {Tool: "standin", Name: "beside.json"}, {Tool: "other", Name: "other.json"}}
	brings := &pluginsYes{say: asIs, open: []model.PluginRef{{Name: "standin", Version: "1.0.0"}}}
	o := ownSettings{folder: "app", plugins: noneOpened{t: t}, say: asIs, release: brings}
	got, err := o.built(t.Context(), toPlace{files: slices.Clone(files)}, projectBooked{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.files) != 0 {
		t.Errorf("the plan places %+v, want nothing", got.files)
	}
	why, way := brings.unanswered()
	if way != brings.way() {
		t.Errorf("the plan ends on %+v, want the approval's way %+v", way, brings.way())
	}
	said := strings.Join(brings.lines(asIs), "\n")
	for _, f := range files {
		at := "app/" + f.Path()
		if !strings.Contains(why, at) || !strings.Contains(said, at+" is not shown: ") {
			t.Errorf("the plan says:\n%s\n%s\nwant %s named", said, why, at)
		}
	}
}
