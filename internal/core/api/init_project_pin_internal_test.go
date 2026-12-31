package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAReplacedPinKeepsItsOwnRules: the pin written over another keeps the
// folder of own rules and the name they start with. Risk: init drops the
// project's own rules.
func TestAReplacedPinKeepsItsOwnRules(t *testing.T) {
	t.Parallel()
	got := ProjectInit{replaced: &model.Pin{Own: "own", Name: "acme"}}.pin()
	if got.Own != "own" || got.Name != "acme" {
		t.Errorf("the pin keeps own %q and name %q", got.Own, got.Name)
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
