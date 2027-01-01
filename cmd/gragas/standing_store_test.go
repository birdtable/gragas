package main

import (
	"reflect"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/clock"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/scaletest"
)

// TestTheStandingQueries asks both sets of the queries that judge standing
// of the real store, one set after the other: the product's limit on a query is
// the wall clock's, and under the race detector the two sets beside each other
// on a hosted runner pass it.
func TestTheStandingQueries(t *testing.T) {
	t.Parallel()
	theFakeAnswersAsTheViewDoes(t)
	theStandingQueriesAnswerAtScale(t)
}

// theFakeAnswersAsTheViewDoes holds the fake of port/testing, which judges standing in Go, to rule_standing on a rule for
// each way a binding counts, blocked ones among them. The store is made as the
// wiring makes it, so its fill runs on the empty rulebook too. Risk: the tests
// of the core pass on the fake while the view says another standing, or the
// fill reads a table that load did not declare. The rules are asked for a few at
// a time, a rule's standing reading its own rows alone: a query of a whole batch
// can pass the limit on a query under the race detector.
func theFakeAnswersAsTheViewDoes(t *testing.T) {
	t.Helper()
	rules, grid, chain := scaletest.StandingRules()
	answer := func(s port.Store) []model.Held {
		var held []model.Held
		for few := range slices.Chunk(rules, 200) {
			got, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: s}, nil, model.Book{Rules: few}, grid, chain)
			if err != nil {
				t.Fatal("the fake against the view: ", err)
			}
			held = append(held, got...)
		}
		return held
	}
	view := answer(hoststore.New(scaletest.TableFiles(), nil, coreapi.StoreFill()...))
	fake := answer(porttest.NewWorld(t).Ports().Store)
	if len(view) != len(rules) || len(fake) != len(rules) {
		t.Fatalf("the fake against the view: %d rules: the view has %d, the fake %d", len(rules), len(view), len(fake))
	}
	blocked, wrong := 0, 0
	for i := range rules {
		for _, m := range view[i].Marks {
			if m == model.MarkBlocked {
				blocked++
			}
		}
		if !reflect.DeepEqual(view[i], fake[i]) {
			if wrong++; wrong <= 5 {
				t.Errorf("the fake against the view: rule %s: the view says %q, the fake %q", rules[i].ID, view[i], fake[i])
			}
		}
	}
	if wrong > 0 {
		t.Errorf("the fake against the view: %d rules of %d differ", wrong, len(rules))
	}
	if blocked == 0 {
		t.Error("the fake against the view: no rule is blocked: the rules no longer bind a conflict")
	}
}

// theStandingQueriesAnswerAtScale: the queries that judge standing, which bind
// each rule, binding and fact as a value, answer for scaleRules rules through
// the real store, inside its limits on a query. The time is said. Risk: check,
// coverage and release all end with an error on a large rulebook.
func theStandingQueriesAnswerAtScale(t *testing.T) {
	t.Helper()
	each, grid, chain := scaletest.StandingRules()
	rules := make([]model.Rule, scaleRules)
	for i := range rules {
		rules[i] = each[i%len(each)]
	}
	start := clock.Clock{}.Now()
	held, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: hoststore.New(scaletest.TableFiles(), nil, coreapi.StoreFill()...)}, nil, model.Book{Rules: rules}, grid, chain)
	if err != nil || len(held) != scaleRules {
		t.Fatalf("at scale: %d rows of %d rules, %v", len(held), scaleRules, err)
	}
	t.Logf("standing of %d rules answered in %d ms", scaleRules, clock.Clock{}.Now().Sub(start).Milliseconds())
}
