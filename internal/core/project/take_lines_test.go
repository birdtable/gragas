package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheTakeLinesOfAMovedRulebookAreThoseThatNameItsRules: the project's lines
// name the moved rulebook's rules bare, and a package's lines as the project
// writes them. Risk: a package's line that lets a rule go in a move is not
// read, or another rulebook's line is held to this one's rules.
func TestTheTakeLinesOfAMovedRulebookAreThoseThatNameItsRules(t *testing.T) {
	t.Parallel()
	own := []model.Take{{Rule: "a.one", Line: 1}, {Subject: "s", Line: 2}}
	packages := []project.PackagePin{{Path: "p/pin.json", Pin: model.Pin{Take: []model.Take{
		{Rule: "second:a.two", Line: 3}, {Rule: "a.three", Line: 4}, {Rule: "third:a.four", Line: 5},
	}}}}
	for first, want := range map[bool][]string{true: {"a.one", "a.two", "a.three"}, false: {"a.one", "a.two"}} {
		var got []string
		for _, l := range project.TakeLines("pin.json", own, packages, "second", first) {
			got = append(got, l.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("with first %v the lines name %v, want %v", first, got, want)
		}
	}
}
