package main

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"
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
// fill reads a table that load did not declare.
func theFakeAnswersAsTheViewDoes(t *testing.T) {
	t.Helper()
	rules, grid, chain := scaletest.StandingRules()
	answer := func(s port.Store) []model.Held {
		held, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: s}, nil, model.Book{Rules: rules}, grid, chain)
		if err != nil {
			t.Fatal("the fake against the view: ", err)
		}
		return held
	}
	view := answer(timedStore{Store: hoststore.New(scaletest.TableFiles(), nil, coreapi.StoreFill()...), t: t, set: "small"})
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
	held, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: timedStore{Store: hoststore.New(scaletest.TableFiles(), nil, coreapi.StoreFill()...), t: t, set: "at scale"}}, nil, model.Book{Rules: rules}, grid, chain)
	if err != nil || len(held) != scaleRules {
		t.Fatalf("at scale: %d rows of %d rules, %v", len(held), scaleRules, err)
	}
	t.Logf("standing of %d rules answered in %d ms", scaleRules, clock.Clock{}.Now().Sub(start).Milliseconds())
}

// timedStore passes every load and query on and logs how long it took, for a
// trial that is never merged.
type timedStore struct {
	port.Store
	t   *testing.T
	set string
}

func (s timedStore) Load(ctx context.Context, tables []ddl.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	start := clock.Clock{}.Now()
	rb, err := s.Store.Load(ctx, tables, checks, definitions, files)
	s.t.Logf("trial %s: load took %d ms, error %v", s.set, clock.Clock{}.Now().Sub(start).Milliseconds(), err)
	if err != nil {
		return nil, err
	}
	return &timedBook{Rulebook: rb, t: s.t, set: s.set}, nil
}

type timedBook struct {
	port.Rulebook
	t     *testing.T
	set   string
	asked int
}

func (b *timedBook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	b.asked++
	words := strings.Fields(query)
	start := clock.Clock{}.Now()
	rows, err := b.Rulebook.Select(ctx, query, params...)
	b.t.Logf("trial %s: query %d took %d ms, %d params, %d rows, error %v: %s", b.set, b.asked,
		clock.Clock{}.Now().Sub(start).Milliseconds(), len(params), len(rows.Rows), err, strings.Join(words[:min(len(words), 14)], " "))
	return rows, err
}
