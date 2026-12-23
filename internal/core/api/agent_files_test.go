package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARefreshPlansFromWhatTheProjectHolds: a listed file as gragas wrote it
// is replaced with no yes, an edited one is named and left, a file the list does not
// hold is asked about, and opting out removes the listed files alone.
// Risk: a person's file replaced or removed without a word.
func TestARefreshPlansFromWhatTheProjectHolds(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{
		".helper/RULES.md": "old index\n", ".helper/go.md": "mine now\n",
		".helper/notes.md": "a person's\n", ".helper/ts.md": "a person's too\n",
	})
	listed := func(p, text string) model.WrittenFile {
		return model.WrittenFile{Path: p, Digest: model.Digest(digest.Prefixed([]byte(text))), Plugin: "helper"}
	}
	harness := plugin.HarnessSpec{Folder: ".helper", Index: "RULES.md"}
	ask := struct {
		Written []model.WrittenFile
		Fresh   []model.AgentFile
	}{
		Written: []model.WrittenFile{
			listed(".helper/RULES.md", "old index\n"), listed(".helper/go.md", "old go\n"), listed(".helper/gone.md", "x\n"),
		},
		Fresh: []model.AgentFile{
			{Path: ".helper/RULES.md", Text: "new index\n"}, {Path: ".helper/go.md", Text: "new go\n"},
			{Path: ".helper/ts.md", Text: "new ts\n"},
		},
	}
	paths := func(targets []model.Target, removed bool) []string {
		var out []string
		for _, x := range targets {
			if x.Delete == removed {
				out = append(out, x.Path)
			}
		}
		return out
	}
	got, err := coreapi.PlanAgentRefresh(w.Ports().Tree, root, "helper", harness, ask.Written, ask.Fresh)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".helper/RULES.md", ".helper/ts.md"}; !slices.Equal(paths(got.Targets, false), want) {
		t.Errorf("writes %v, want %v", paths(got.Targets, false), want)
	}
	if !slices.Equal(got.Edited, []string{".helper/go.md"}) || !slices.Equal(got.Asked, []string{".helper/ts.md"}) {
		t.Errorf("edited %v, asked %v", got.Edited, got.Asked)
	}

	ask.Fresh = nil
	out, err := coreapi.PlanAgentRefresh(w.Ports().Tree, root, "helper", harness, ask.Written, ask.Fresh)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{".helper/RULES.md"}; !slices.Equal(paths(out.Targets, true), want) || len(paths(out.Targets, false)) > 0 {
		t.Errorf("opting out removes %v and writes %v, want %v removed", paths(out.Targets, true), paths(out.Targets, false), want)
	}
	if len(out.Written) != 1 || out.Written[0] != ask.Written[1] {
		t.Errorf("the list after opting out: %+v", out.Written)
	}
}
