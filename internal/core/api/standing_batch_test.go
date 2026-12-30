package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestStandingIsAskedInBatchesAndAnsweredInOrder: rules of more rows than one
// query binds are asked in several, and each rule has its one row, in order.
func TestStandingIsAskedInBatchesAndAnsweredInOrder(t *testing.T) {
	t.Parallel()
	var rules []model.Rule
	var want []model.RuleID
	for _, id := range []model.RuleID{"a.b.1", "a.b.2"} {
		for range 1500 {
			rules = append(rules, model.Rule{ID: id, Status: model.Active, Strength: model.Must})
			want = append(want, id)
		}
	}
	asks, err := link.StandingAsks(rules, nil, model.Chain{})
	if err != nil || len(asks) != 2 {
		t.Fatalf("%d asks, %v; want 2", len(asks), err)
	}
	held, err := coreapi.ViewStanding(t.Context(), porttest.NewWorld(t).Ports(), nil, model.Book{Rules: rules}, nil, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	var got []model.RuleID
	for _, h := range held {
		got = append(got, h.Rule)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%d rows, want %d in the order asked", len(got), len(want))
	}
}
