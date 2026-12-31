package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPairsFolderNotAskedForKeepsItsRulebooksID: a finding on a folder of a
// later rulebook's release names that rulebook. Risk: it reads as the first
// rulebook's rule of the same id.
func TestAPairsFolderNotAskedForKeepsItsRulebooksID(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	root := w.Seed("/second", map[string]string{
		"pairs/go.a.1/1/good.go": "a\n", "pairs/go.a.1/1/bad.go": "b\n",
		"pairs/go.a.2/1/good.go": "a\n", "pairs/go.a.2/1/bad.go": "b\n",
	})
	of := func(model.RuleID) (model.Root, model.RuleID) { return root, "go.a.1" }
	got, err := loadPairs(w.Ports(), nil, of, []model.Rule{{ID: "second:go.a.1", Pairs: []model.Pair{{Number: 1, Target: model.TargetSource}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Pairs) != 1 || got.Pairs[0].Rule != "second:go.a.1" {
		t.Errorf("the pairs are %+v", got.Pairs)
	}
	if len(got.Findings) != 1 || got.Findings[0].Rule != "second:go.a.2" {
		t.Errorf("the findings are %+v", got.Findings)
	}
}
