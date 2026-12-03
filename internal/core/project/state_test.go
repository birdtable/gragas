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
