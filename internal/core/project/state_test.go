package project_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestFoundReplacesATool's row and keeps the others, sorted by name.
func TestFoundReplacesAToolsRow(t *testing.T) {
	t.Parallel()
	held := model.ProjectState{Tools: []model.StateTool{{Name: "node", Version: "22.0.0"}, {Name: "task", Version: "3.0.0"}}}
	got := project.Found(held, []model.StateTool{{Name: "task", Version: "3.1.0", Step: "adapter"}, {Name: "eslint", Version: "9.30.0"}})
	want := []model.StateTool{{Name: "eslint", Version: "9.30.0"}, {Name: "node", Version: "22.0.0"}, {Name: "task", Version: "3.1.0", Step: "adapter"}}
	if !reflect.DeepEqual(got.Tools, want) {
		t.Errorf("tools %+v, want %+v", got.Tools, want)
	}
	if held.Tools[1].Version != "3.0.0" {
		t.Errorf("Found changed the state it was given: %+v", held.Tools)
	}
}

// TestToolRowRecordsWhatWasFound: a row carries the version the tool reported,
// the step that held it and whether the release was proven on it; a version
// that was not established makes no row, and a step the file cannot hold is
// left out of it.
func TestToolRowRecordsWhatWasFound(t *testing.T) {
	t.Parallel()
	tested := &model.Tested{Tools: []model.Version{{Name: "eslint", Version: "9.30.0"}}}
	for _, c := range []struct {
		name   string
		found  model.Found
		tested *model.Tested
		want   model.StateTool
		ok     bool
	}{
		{"eslint", model.Found{Version: "9.30.0", Step: "adapter"}, tested, model.StateTool{Name: "eslint", Version: "9.30.0", Tested: true, Step: "adapter"}, true},
		{"eslint", model.Found{Version: "9.31.0", Step: "tools-file"}, tested, model.StateTool{Name: "eslint", Version: "9.31.0", Step: "tools-file"}, true},
		{"eslint", model.Found{Version: "9.30.0", Step: "elsewhere"}, nil, model.StateTool{Name: "eslint", Version: "9.30.0"}, true},
		{"eslint", model.Found{Step: "settings"}, tested, model.StateTool{}, false},
	} {
		got, ok := project.ToolRow(c.name, c.found, c.tested)
		if ok != c.ok || got != c.want {
			t.Errorf("%+v: row %+v, %v; want %+v, %v", c.found, got, ok, c.want, c.ok)
		}
	}
}
