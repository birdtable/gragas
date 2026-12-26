package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A rule bound only at a target the tool's plugin doesn't serve is not counted
// as one the tool enforces.
func TestInitCountsUnservedRulesApart(t *testing.T) {
	t.Parallel()
	at := func(target model.TargetType) []model.Binding {
		return []model.Binding{{Tool: "standin", Target: target, Key: "k"}}
	}
	source := model.TargetType(plugin.TargetSource)
	book := model.Book{Rules: []model.Rule{
		{ID: "base.a.1", Status: model.Active, Bindings: at(source)},
		{ID: "base.a.2", Status: model.Active, Bindings: at("elsewhere")},
	}}
	tools := map[string]plugin.Tool{"standin": {Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}}}
	lines := summarySection(ProjectInit{Parts: []string{"base"}}, book, tools).Lines
	for _, want := range []string{
		"2 rules apply to the parts followed",
		"1 are bound to a tool, which enforces them when the project runs it",
		"1 are bound to a tool at a target its plugin doesn't serve, so no tool enforces them",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("summary = %q, want %q", lines, want)
		}
	}
}
