package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestALineWithOverGivesNoValue: a line with over is in the book already or no
// longer answers; a line that holds gives its value in its folders, also past
// its review_by, which is the day to look at it again.
// Planted failure: a line that holds nothing of the release gives its value all
// the same, and a config with that value is clean.
func TestALineWithOverGivesNoValue(t *testing.T) {
	t.Parallel()
	line := func(key string, more func(*model.PinChange)) project.Changed {
		c := model.PinChange{Value: 5, In: []string{"a"}}
		more(&c)
		return project.Changed{Tool: "standin", Key: key, Line: c}
	}
	got := givenOf("base", []project.Changed{
		line("holds", func(*model.PinChange) {}),
		line("past", func(c *model.PinChange) { c.ReviewBy = "2026-12-31" }),
		line("over", func(c *model.PinChange) { c.Over = []model.PinOver{{}} }),
	})
	for key, want := range map[string]bool{"holds": true, "past": true, "over": false} {
		if _, ok := got.at("standin", key, "base/a"); ok != want {
			t.Errorf("the line %q gives a value: %v, want %v", key, ok, want)
		}
	}
	if _, ok := got.at("standin", "holds", "base"); ok {
		t.Error("a line gives its value outside its folders")
	}
}

// TestABindingWithNeitherValueNorOptionsIsGivenNone: a rule that only shares a
// setting keeps saying nothing of it, and takes what the others say.
// Planted failure: a line's value is written into it, so it states one.
func TestABindingWithNeitherValueNorOptionsIsGivenNone(t *testing.T) {
	t.Parallel()
	given := givenValues{{tool: "t", key: "k", value: map[string]any{"max": 5}, folders: []string{}}}
	if got := given.binding(model.Binding{Tool: "t", Key: "k"}, ""); got.Value != nil || got.Options != nil {
		t.Errorf("a binding that only shares the key is given %v and %v", got.Value, got.Options)
	}
	if got := given.binding(model.Binding{Tool: "t", Key: "k", Options: map[string]any{"max": 3}}, ""); got.Options["max"] != 5 {
		t.Errorf("a binding with options is given %v", got.Options)
	}
}

// TestOnlyThePlacedFileIsHeldToAnotherFoldersValue: a config a line covers is
// held to the value, the placed file to the line as written, and any other
// config to the release's.
// Planted failure: a config of the project's own, which the line doesn't cover,
// is held to the build that holds the line.
func TestOnlyThePlacedFileIsHeldToAnotherFoldersValue(t *testing.T) {
	t.Parallel()
	c := &changedSides{
		given:   givenValues{{folders: []string{"sub"}}},
		whole:   []map[int]map[string][]byte{{0: {"f": []byte("whole")}}},
		written: []map[int]map[string][]byte{{0: {"f": []byte("written")}}},
	}
	for name, is := range map[string]struct {
		folder string
		placed bool
		want   string
	}{
		"covered":                 {folder: "sub/a", want: "whole"},
		"covered, the placed":     {folder: "sub", placed: true, want: "whole"},
		"not covered, placed":     {placed: true, want: "written"},
		"not covered, not placed": {folder: "other"},
	} {
		if got := string(c.sideOf(0, is.folder, is.placed)[0]["f"]); got != is.want {
			t.Errorf("%s: held to %q, want %q", name, got, is.want)
		}
	}
}
