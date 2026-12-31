package main

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/clock"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"github.com/birdtable/gragas/internal/scaletest"
)

// standingQueryLimit is the time one query that judges standing may take in
// these tests: half the product's limit, so a query near that limit is red with
// its time before a slower run passes it.
const standingQueryLimit = 5 * time.Second

// timedStore is a store whose rulebook's queries are each timed: one past
// standingQueryLimit fails t with its time.
type timedStore struct {
	port.Store
	t     *testing.T
	asked *atomic.Int64
}

func timed(t *testing.T, s port.Store) timedStore {
	t.Helper()
	asked := new(atomic.Int64)
	t.Cleanup(func() {
		if asked.Load() == 0 {
			t.Error("no query was timed")
		}
	})
	return timedStore{s, t, asked}
}

func (s timedStore) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	book, err := s.Store.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		return nil, err
	}
	return timedBook{book, s}, nil
}

type timedBook struct {
	port.Rulebook
	of timedStore
}

func (b timedBook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	start := clock.Clock{}.Now()
	rows, err := b.Rulebook.Select(ctx, query, params...)
	n, took := b.of.asked.Add(1), clock.Clock{}.Now().Sub(start)
	if took > standingQueryLimit {
		b.of.t.Errorf("query %d took %d ms, above %d", n, took.Milliseconds(), standingQueryLimit.Milliseconds())
	}
	return rows, err
}

// TestTheFakeStoreAnswersTheStandingQueryAsTheViewDoes holds the fake of
// port/testing, which judges standing in Go, to rule_standing on a rule for
// each way a binding counts, blocked ones among them. The store is made as the
// wiring makes it, so its fill runs on the empty rulebook too. Risk: the tests
// of the core pass on the fake while the view says another standing, or the
// fill reads a table that load did not declare.
//
// It has no t.Parallel, as TestStandingAnswersAtScaleRules has none: the
// product's limit on a query is the wall clock's, and under the race detector
// two of these queries beside each other on a hosted runner pass it.
//
//nolint:paralleltest // serial: its queries run beside no other test of the package; the limit is the store's
func TestTheFakeStoreAnswersTheStandingQueryAsTheViewDoes(t *testing.T) {
	rules, grid, chain := scaletest.StandingRules()
	answer := func(s port.Store) []model.Held {
		held, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: s}, nil, model.Book{Rules: rules}, grid, chain)
		if err != nil {
			t.Fatal(err)
		}
		return held
	}
	view := answer(timed(t, hoststore.New(scaletest.TableFiles(), nil, coreapi.StoreFill()...)))
	fake := answer(porttest.NewWorld(t).Ports().Store)
	if len(view) != len(rules) || len(fake) != len(rules) {
		t.Fatalf("%d rules: the view has %d, the fake %d", len(rules), len(view), len(fake))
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
				t.Errorf("rule %s: the view says %q, the fake %q", rules[i].ID, view[i], fake[i])
			}
		}
	}
	if wrong > 0 {
		t.Errorf("%d rules of %d differ", wrong, len(rules))
	}
	if blocked == 0 {
		t.Error("no rule is blocked: the rules no longer bind a conflict")
	}
}

// TestStandingAnswersAtScaleRules: the queries that judge standing, which bind
// each rule, binding and fact as a value, answer for scaleRules rules through
// the real store, inside its limits on a query. The time is said. Risk: check,
// coverage and release all end with an error on a large rulebook.
//
//nolint:paralleltest // serial: its queries run beside no other test of the package; the limit is the store's
func TestStandingAnswersAtScaleRules(t *testing.T) {
	each, grid, chain := scaletest.StandingRules()
	rules := make([]model.Rule, scaleRules)
	for i := range rules {
		rules[i] = each[i%len(each)]
	}
	start := clock.Clock{}.Now()
	held, err := coreapi.ViewStanding(t.Context(), port.Ports{Store: timed(t, hoststore.New(scaletest.TableFiles(), nil, coreapi.StoreFill()...))}, nil, model.Book{Rules: rules}, grid, chain)
	if err != nil || len(held) != scaleRules {
		t.Fatalf("%d rows of %d rules, %v", len(held), scaleRules, err)
	}
	t.Logf("standing of %d rules answered in %d ms", scaleRules, clock.Clock{}.Now().Sub(start).Milliseconds())
}
