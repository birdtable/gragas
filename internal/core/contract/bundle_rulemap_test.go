package contract_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// TestABundlesRuleMapsReadBackRowByRow: each map a bundle publishes reads
// back toward its rulebook, in the bundle's order, each row as written: an
// absent left or arrived is empty, never another row's, and the reason comes
// with it. A bundle with no map has none. Risk: a row read with a neighbour's
// rule, so a switch's plan names the wrong rule arrived at.
func TestABundlesRuleMapsReadBackRowByRow(t *testing.T) {
	t.Parallel()
	id := func(s string) *mc.ID { v := mc.ID(s); return &v }
	why := mc.Reason("split in two")
	doc := mc.BundleDocument{RuleMap: []mc.RuleMap{
		{Rulebook: "globex", Rows: []mc.RuleMapRows{
			{Left: id("a.1"), Arrived: id("g.1"), Mark: "same"},
			{Left: id("a.2"), Mark: "none", Reason: &why},
			{Arrived: id("g.9"), Mark: "none"},
		}},
		{Rulebook: "initech", Rows: []mc.RuleMapRows{{Left: id("a.1"), Arrived: id("i.1"), Mark: "tighter"}}},
	}}
	got := contract.RuleMapsOf(doc)
	want := []model.BundleRuleMap{
		{Toward: "globex", Rows: []model.RuleMapRow{
			{Left: "a.1", Arrived: "g.1", Mark: model.MapSame},
			{Left: "a.2", Mark: model.MapNone, Reason: "split in two"},
			{Arrived: "g.9", Mark: model.MapNone},
		}},
		{Toward: "initech", Rows: []model.RuleMapRow{{Left: "a.1", Arrived: "i.1", Mark: model.MapTighter}}},
	}
	if !slices.EqualFunc(got, want, func(a, b model.BundleRuleMap) bool { return a.Toward == b.Toward && slices.Equal(a.Rows, b.Rows) }) {
		t.Errorf("RuleMapsOf = %+v, want %+v", got, want)
	}
	if none := contract.RuleMapsOf(mc.BundleDocument{}); len(none) != 0 {
		t.Errorf("a bundle with no map reads %+v", none)
	}
}
