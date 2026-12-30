package coreapi

import (
	"fmt"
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
		"1 is bound to a tool, which enforces it when the project runs it",
		"1 is bound to a tool at a target its plugin doesn't serve, so no tool enforces it",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("summary = %q, want %q", lines, want)
		}
	}
}

// Each count of the summary reads as English for none, one and two.
func TestInitSaysEachCountForNoneOneAndTwo(t *testing.T) {
	t.Parallel()
	source := model.TargetType(plugin.TargetSource)
	tools := map[string]plugin.Tool{"standin": {Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}}}
	bound := func(target model.TargetType) model.Rule {
		return model.Rule{Bindings: []model.Binding{{Tool: "standin", Target: target, Key: "k"}}}
	}
	for n, want := range [][]string{
		{
			"0 rules apply to the parts followed",
			"0 are bound to a tool, which enforces them when the project runs it",
			"0 are held only by review text",
		},
		{
			"3 rules apply to the parts followed",
			"1 is bound to a tool, which enforces it when the project runs it",
			"1 is bound to a tool at a target its plugin doesn't serve, so no tool enforces it",
			"1 is held only by review text",
			"no kind is named and 1 rule depends on one, so check will end red: name the project's kinds with --tags, as kind:<name>",
		},
		{
			"6 rules apply to the parts followed",
			"2 are bound to a tool, which enforces them when the project runs it",
			"2 are bound to a tool at a target its plugin doesn't serve, so no tool enforces them",
			"2 are held only by review text",
			"no kind is named and 2 rules depend on one, so check will end red: name the project's kinds with --tags, as kind:<name>",
		},
	} {
		var book model.Book
		for range n {
			for _, r := range []model.Rule{bound(source), bound("elsewhere"), {}, {Scope: &model.RuleScope{Kinds: []string{"cli"}}}} {
				r.ID, r.Status = model.RuleID(fmt.Sprintf("base.a.%d", len(book.Rules)+1)), model.Active
				book.Rules = append(book.Rules, r)
			}
		}
		lines := summarySection(ProjectInit{Parts: []string{"base"}}, book, tools).Lines
		for _, w := range want {
			if !slices.Contains(lines, w) {
				t.Errorf("of %d: summary = %q, want %q", n, lines, w)
			}
		}
	}
	book := model.Book{Rules: []model.Rule{{ID: "base.a.1", Status: model.Active}}}
	lines := summarySection(ProjectInit{Parts: []string{"base"}}, book, tools).Lines
	if want := "1 rule applies to the parts followed"; !slices.Contains(lines, want) {
		t.Errorf("summary = %q, want %q", lines, want)
	}
}
