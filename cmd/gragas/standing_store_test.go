package main

import (
	"reflect"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/clock"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/scaletest"
)

// TestTheFakeStoreAnswersTheStandingQueryAsTheViewDoes holds the fake of port/testing, which judges standing in Go, to rule_standing on a rule for
// each way a binding counts, blocked ones among them. The store is made as the
// wiring makes it, so its fill runs on the empty rulebook too. Risk: the tests
// of the core pass on the fake while the view says another standing, or the
// fill reads a table that load did not declare.
func TestTheFakeStoreAnswersTheStandingQueryAsTheViewDoes(t *testing.T) {
	t.Parallel()
	rules, grid, chain := scaletest.StandingRules()
	answer := func(s port.Store) []model.Held {
		held, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: s}, nil, model.Book{Rules: rules}, grid, chain)
		if err != nil {
			t.Fatal("the fake against the view: ", err)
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

// TestStandingAnswersAtScaleRules: the queries that judge standing, which bind
// each rule, binding and fact as a value, answer for scaleRules rules through
// the real store, inside its limits on a query. The time is said. Risk: check,
// coverage and release all end with an error on a large rulebook.
//
// A query is limited by the wall clock, so the test runs beside no other of
// the package, and the release tier leaves it out of its -race run
// (SCALE_ALONE) and asks it in test-heavy, which runs alone. The same code
// runs under -race on a small book
// (TestTheFakeStoreAnswersTheStandingQueryAsTheViewDoes).
//
//nolint:paralleltest // serial: the wall clock limit of a query, which tests beside it use up
func TestStandingAnswersAtScaleRules(t *testing.T) {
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
