package link_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestEachRefusalOfAListIsItsOwnFindingAndPromisesNoMore: with the whole list
// nothing may follow, and a refusal at no entry names no rule.
func TestEachRefusalOfAListIsItsOwnFindingAndPromisesNoMore(t *testing.T) {
	t.Parallel()
	entry := link.Entry{Rules: []model.RuleID{"x.a.1"}, Binding: model.Binding{Tool: "zq-tool", Target: "code", Key: "e1"}}
	got := link.Findings(link.Facts{Refused: []link.PluginRefusal{
		{Tool: "zq-tool", Entry: entry, Path: "/entries/0/value", Says: "no", Listed: true},
		{Tool: "zq-tool", Path: "/mark", Says: "nor this", Listed: true},
	}})
	var msgs []string
	for _, f := range got {
		msgs = append(msgs, string(f.Rule)+"|"+f.Msg+"|"+f.Fix)
	}
	want := []string{
		"x.a.1|the plugin of zq-tool refused e1 of x.a.1 at /entries/0/value: no|mend that binding under bindings in the rule x.a.1",
		"|the plugin of zq-tool refused its preset at /mark: nor this|gragas preset",
	}
	if !slices.Equal(msgs, want) {
		t.Errorf("the findings are\n%q\nwant\n%q", msgs, want)
	}
}
