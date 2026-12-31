package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAReplacedPinKeepsItsOwnRules: the pin written over another keeps the
// folder of own rules, the name they start with and the folders
// not_our_renderings names. Risk: init drops the project's own rules, or
// builds without what the file says.
func TestAReplacedPinKeepsItsOwnRules(t *testing.T) {
	t.Parallel()
	old := &model.Pin{Own: "own", Name: "acme", Require: []string{"owner"}, NotOurRenderings: []model.NotOurRendering{{Folder: "testdata"}}}
	got := ProjectInit{replaced: old}.pin()
	if got.Own != "own" || got.Name != "acme" || len(got.NotOurRenderings) != 1 || !slices.Equal(got.Require, old.Require) {
		t.Errorf("the pin keeps own %q, name %q, require %v and renderings %v", got.Own, got.Name, got.Require, got.NotOurRenderings)
	}
}

// TestTheLinesThatGoWithAPinAreBounded: each kind of line is named by its word
// and what it names, twenty at most and then the count of the rest. Risk: a long
// pin buries the plan.
func TestTheLinesThatGoWithAPinAreBounded(t *testing.T) {
	t.Parallel()
	old := &model.Pin{
		Changes: []model.PinChange{{Rule: "std.errors.3"}},
		Skips:   []model.Skip{{Tag: "area:x"}, {Subject: "testing"}},
		Take:    []model.Take{{Rule: "std.errors.1"}},
	}
	want := []string{`change "std.errors.3"`, `skip "area:x"`, `skip "subject:testing"`, `take "std.errors.1"`}
	if got := droppedLines(old, nil); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	for range mostDropped {
		old.Take = append(old.Take, model.Take{Rule: "std.errors.2"})
	}
	if got := droppedLines(old, nil); len(got) != mostDropped+1 || got[mostDropped] != "and 4 more" {
		t.Errorf("%d lines, the last %q", len(got), got[len(got)-1])
	}
}
