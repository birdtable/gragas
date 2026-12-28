package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARowWithNoRuleBoundHidesNoUnopenedPlugin: a row of no tool stands beside
// the dropped rows, and the plugin that did not open is named all the same.
// Risk: it goes unnamed again.
func TestARowWithNoRuleBoundHidesNoUnopenedPlugin(t *testing.T) {
	t.Parallel()
	p := pluginTools{naming: func() []model.NotChecked { return []model.NotChecked{{Msg: "named"}} }}
	gone := map[string]bool{"t": true}
	rows := []model.NotChecked{{Tool: "t", Bindings: 1}, {Msg: "the places were not filled"}}
	if got := p.leftUnnamed(rows, gone); len(got) != 1 {
		t.Errorf("the rows = %+v, want the plugin named", got)
	}
	rows = append(rows, model.NotChecked{Tool: "u", Bindings: 1})
	if got := p.leftUnnamed(rows, gone); got != nil {
		t.Errorf("with a row that stays = %+v, want none", got)
	}
}
