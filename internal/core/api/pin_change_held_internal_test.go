package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestALineWithOverOrPastItsDateGivesNoValue: a line with over is in the book
// already or no longer answers, and one past its review_by is no longer the
// project's; a line that holds gives its value in its folders.
// Planted failure: a line that holds nothing of the release gives its value all
// the same, and a config with that value is clean.
func TestALineWithOverOrPastItsDateGivesNoValue(t *testing.T) {
	t.Parallel()
	const day = "2027-01-01"
	line := func(key string, more func(*model.PinChange)) project.Changed {
		c := model.PinChange{Value: 5, In: []string{"a"}}
		more(&c)
		return project.Changed{Tool: "standin", Key: key, Line: c}
	}
	got := givenOf("base", []project.Changed{
		line("holds", func(*model.PinChange) {}),
		line("today", func(c *model.PinChange) { c.ReviewBy = day }),
		line("past", func(c *model.PinChange) { c.ReviewBy = "2026-12-31" }),
		line("over", func(c *model.PinChange) { c.Over = []model.PinOver{{}} }),
	}, day)
	for key, want := range map[string]bool{"holds": true, "today": true, "past": false, "over": false} {
		if _, ok := got.at("standin", key, "base/a"); ok != want {
			t.Errorf("the line %q gives a value: %v, want %v", key, ok, want)
		}
	}
	if _, ok := got.at("standin", "holds", "base"); ok {
		t.Error("a line gives its value outside its folders")
	}
}
