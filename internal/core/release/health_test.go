package release_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

func healthRule(id string, status model.Status, reviewBy string, withAll bool) model.Rule {
	r := model.Rule{ID: model.RuleID(id), Status: status, ReviewBy: reviewBy}
	if withAll {
		r.Sources = []model.Citation{{}}
		r.Pairs = []model.Pair{{}}
	}
	return r
}

func number(t *testing.T, h release.Health, name string) release.HealthNumber {
	t.Helper()
	if len(h.Sets) != 1 {
		t.Fatalf("a rulebook publishes one set, got %d", len(h.Sets))
	}
	for _, n := range h.Sets[0].Numbers {
		if n.Name == name {
			return n
		}
	}
	t.Fatalf("no number %q", name)
	return release.HealthNumber{}
}

func want(t *testing.T, h release.Health, name string, v float64) {
	t.Helper()
	n := number(t, h, name)
	if n.Value == nil || *n.Value != v {
		t.Errorf("%s = %v (%q), want %v", name, n.Value, n.Reason, v)
	}
}

func TestTheSevenNumbersComeInS29sOrder(t *testing.T) {
	t.Parallel()
	h := release.HealthOf(release.HealthTruth{}, model.ProofGrid{}, model.Book{Rules: []model.Rule{healthRule("a.b.1", model.Active, "", false)}}, nil, "2026-11-07")
	var got []string
	for _, n := range h.Sets[0].Numbers {
		got = append(got, n.Name)
	}
	if !slices.Equal(got, release.HealthNames()) || len(got) != 7 {
		t.Errorf("numbers %v, want %v", got, release.HealthNames())
	}
	if h.Sets[0].Label != release.HealthLabel || h.Sets[0].Resolved {
		t.Errorf("set %+v: a rulebook's one set is the release's own", h.Sets[0])
	}
}

func TestARulebookWithNoRulesSaysNoRulesNeverZero(t *testing.T) {
	t.Parallel()
	h := release.HealthOf(release.HealthTruth{}, model.ProofGrid{}, model.Book{}, nil, "2026-11-07")
	if !h.Sets[0].NoRules {
		t.Error("the set does not say it has no rules")
	}
	for _, n := range h.Sets[0].Numbers {
		if n.Value != nil || n.Reason != release.NoRules {
			t.Errorf("%s = %v (%q), want null with %q", n.Name, n.Value, n.Reason, release.NoRules)
		}
	}
}

func TestANumberThatCannotBeEstablishedIsNullWithAReasonNeverZero(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{healthRule("a.b.1", model.Proposed, "", false)}}
	h := release.HealthOf(release.HealthTruth{}, model.ProofGrid{Cells: []model.Cell{{Result: model.TruthNotRun}, {Result: model.TruthReviewed}}}, book, nil, "2026-11-07")
	for _, name := range []string{release.HealthRulesHeld, release.HealthEntriesExplained, release.HealthProofPassRate,
		release.HealthCompleteness, release.HealthReviewCurrency, release.HealthDaysToActive} {
		if n := number(t, h, name); n.Value != nil || n.Reason == "" {
			t.Errorf("%s = %v (%q), want null with a reason", name, n.Value, n.Reason)
		}
	}
	want(t, h, release.HealthAttentionSize, 0)
}

func TestRatiosAreExactToFourPlacesRoundedHalfToEven(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		pass, fail int
		want       float64
	}{
		{11, 2, 0.8462}, // 0.846153...
		{3, 1, 0.75},
		{1, 0, 1},
		{0, 3, 0}, // zero ran-and-passed is a real zero: three ran
		{1, 15, 0.0625},
		{1, 31999, 0}, // 0.00003125 rounds down
		{1, 7, 0.125},
	} {
		cells := slices.Repeat([]model.Cell{{Result: model.TruthPass}}, c.pass)
		cells = append(cells, slices.Repeat([]model.Cell{{Result: model.TruthFail}}, c.fail)...)
		h := release.HealthOf(release.HealthTruth{ProofComplete: true}, model.ProofGrid{Cells: cells}, model.Book{Rules: []model.Rule{healthRule("a.b.1", model.Active, "", false)}}, nil, "2026-11-07")
		want(t, h, release.HealthProofPassRate, c.want)
	}
	// 1/32 = 0.03125 is a tie at four places: half to even gives 0.0312, and
	// 3/32 = 0.09375 gives 0.0938.
	for _, c := range []struct {
		pass, fail int
		want       float64
	}{{1, 31, 0.0312}, {3, 29, 0.0938}} {
		cells := slices.Repeat([]model.Cell{{Result: model.TruthPass}}, c.pass)
		cells = append(cells, slices.Repeat([]model.Cell{{Result: model.TruthFail}}, c.fail)...)
		h := release.HealthOf(release.HealthTruth{ProofComplete: true}, model.ProofGrid{Cells: cells}, model.Book{Rules: []model.Rule{healthRule("a.b.1", model.Active, "", false)}}, nil, "2026-11-07")
		want(t, h, release.HealthProofPassRate, c.want)
	}
}

func TestEachNumberIsItsDerivation(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		healthRule("a.b.1", model.Active, "2026-12-01", true),
		healthRule("a.b.2", model.Active, "2026-10-01", true),
		healthRule("a.b.3", model.Trial, "", false),
		healthRule("a.b.4", model.Proposed, "2020-01-01", false),
		healthRule("a.b.5", model.Retired, "2020-01-01", false),
	}
	truth := release.HealthTruth{
		ProofComplete: true,
		Coverage: model.Coverage{
			// a.b.1 and a.b.3 have a binding, a.b.1's passed; a.b.2 has none.
			Rules:    []model.CoverRule{{Rule: "a.b.1", Held: true, Entries: []string{"t k"}}, {Rule: "a.b.3", Entries: []string{"t j"}}, {Rule: "a.b.4", Held: true, Entries: []string{"t i"}}},
			Entries:  []model.CoverEntry{{Rules: []model.RuleID{"a.b.1"}}, {Rules: []model.RuleID{"a.b.3"}}},
			Unmapped: []model.CoverUnmapped{{}},
		},
		Held: []model.Held{{Rule: "a.b.3", Standing: model.StandingEnforced, Marks: []model.Mark{model.MarkUnproven}}},
	}
	grid := model.ProofGrid{Cells: []model.Cell{{Result: model.TruthPass}, {Result: model.TruthFail}, {Result: model.TruthNotRun}, {Result: model.TruthReviewed}}}
	history := []model.HistoryEntry{
		{Number: 1, Entity: "rule:a.b.1", After: model.Lifecycle{Status: model.Proposed}, When: "2026-09-01T10:00:00Z"},
		{Number: 2, Entity: "rule:a.b.1", Kind: "promote", Decision: "wrap", After: model.Lifecycle{Status: model.Active}, When: "2026-09-04T09:00:00Z"},
		{Number: 3, Entity: "rule:a.b.2", After: model.Lifecycle{Status: model.Proposed}, When: "2026-09-01T23:59:59Z"},
		{Number: 4, Entity: "rule:a.b.2", After: model.Lifecycle{Status: model.Active}, When: "2026-09-02T00:00:01Z"},
	}
	h := release.HealthOf(truth, grid, model.Book{Rules: rules}, history, "2026-11-07")
	want(t, h, release.HealthRulesHeld, 0.6667)        // a.b.1, a.b.3 of three live
	want(t, h, release.HealthEntriesExplained, 0.6667) // 2 of 2+1
	want(t, h, release.HealthProofPassRate, 0.5)
	want(t, h, release.HealthCompleteness, 0.5) // a.b.1 only, of two active
	want(t, h, release.HealthReviewCurrency, 0.5)
	want(t, h, release.HealthAttentionSize, 4) // a.b.2, a.b.3, and the overdue review-by of a.b.4 and a.b.5
	want(t, h, release.HealthDaysToActive, 1)  // days 3 and 1: the lower middle
}

// TestARuleIsHeldWhenABindingNamesItNotWhenAProofPassed: the contract's
// rules-held is the live rules with at least one entry in the coverage. A rule
// whose binding has not passed a proof is held, and a rule with no binding is
// not, whatever its Held flag says.
func TestARuleIsHeldWhenABindingNamesItNotWhenAProofPassed(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		healthRule("a.b.1", model.Active, "", false), // a binding, its proof not run
		healthRule("a.b.2", model.Active, "", false), // no binding, but flagged held
		healthRule("a.b.3", model.Trial, "", false),  // a binding, its proof passed
		healthRule("a.b.4", model.Active, "", false), // no binding
	}}
	truth := release.HealthTruth{Coverage: model.Coverage{Rules: []model.CoverRule{
		{Rule: "a.b.1", Entries: []string{"t k"}},
		{Rule: "a.b.2", Held: true, Entries: []string{}},
		{Rule: "a.b.3", Held: true, Entries: []string{"t j"}},
		{Rule: "a.b.4", Entries: []string{}},
	}}}
	h := release.HealthOf(truth, model.ProofGrid{}, book, nil, "2026-11-07")
	want(t, h, release.HealthRulesHeld, 0.5)
	if n := number(t, h, release.HealthRulesHeld); n.Num != 2 || n.Den != 4 {
		t.Errorf("rules-held is %d/%d, want 2/4", n.Num, n.Den)
	}
}

// TestAttentionSizeCountsTheContractsKindsOverEveryRule: each of the kinds the
// contract counts makes its rule count once; a missing source, pair or decision
// is asked of a live rule only and every other kind of any rule; a rule that
// lacks nothing does not count.
func TestAttentionSizeCountsTheContractsKindsOverEveryRule(t *testing.T) {
	t.Parallel()
	full := func(id string, status model.Status, reviewBy, zeroBy string) model.Rule {
		r := healthRule(id, status, reviewBy, true)
		r.ZeroBy = zeroBy
		return r
	}
	history := []model.HistoryEntry{}
	for _, id := range []string{"c.k.0", "c.k.1", "c.k.2", "c.k.3", "c.k.4", "c.k.5", "c.k.6", "c.k.7", "c.k.8"} {
		history = append(history, model.HistoryEntry{Entity: "rule:" + id, Decision: "d"})
	}
	book := model.Book{Rules: []model.Rule{
		full("c.k.0", model.Active, "2026-12-01", ""),             // lacks nothing
		full("c.k.1", model.Active, "2026-10-01", ""),             // overdue review-by
		full("c.k.2", model.Active, "", "2026-10-01"),             // planned past zero-by
		full("c.k.3", model.Active, "", ""),                       // unproven binding
		full("c.k.4", model.Trial, "", ""),                        // blocked binding
		healthRule("c.k.5", model.Active, "", false),              // no source, no pair
		full("c.k.6", model.Active, "", "2026-10-01"),             // zero-by passed, but held enforced
		healthRule("c.k.7", model.Proposed, "", false),            // proposed: nothing asked
		full("c.k.8", model.Retired, "2020-01-01", ""),            // retired, overdue review-by: counts, the kind is asked of every rule
		full("c.k.9", model.Active, "", ""),                       // no decision named
		healthRule("c.k.10", model.Proposed, "2020-01-01", false), // proposed, overdue review-by: counts
	}}
	truth := release.HealthTruth{Held: []model.Held{
		{Rule: "c.k.2", Standing: model.StandingPlanned},
		{Rule: "c.k.3", Standing: model.StandingEnforced, Marks: []model.Mark{model.MarkUnproven}},
		{Rule: "c.k.4", Standing: model.StandingPlanned, Marks: []model.Mark{model.MarkBlocked}},
		{Rule: "c.k.6", Standing: model.StandingEnforced},
	}}
	h := release.HealthOf(truth, model.ProofGrid{}, book, history, "2026-11-07")
	// c.k.1, .2, .3, .4, .5, .8, .9 and .10
	want(t, h, release.HealthAttentionSize, 8)
}

func TestTheDaysToActiveAreHistoryDatesAndOrderedByNumber(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{healthRule("a.b.1", model.Active, "", false)}}
	h := []model.HistoryEntry{
		{Number: 2, Entity: "rule:a.b.1", After: model.Lifecycle{Status: model.Active}, When: "2026-09-11T00:00:00Z"},
		{Number: 1, Entity: "rule:a.b.1", After: model.Lifecycle{Status: model.Proposed}, When: "2026-09-01T00:00:00Z"},
	}
	want(t, release.HealthOf(release.HealthTruth{}, model.ProofGrid{}, book, h, "2026-11-07"), release.HealthDaysToActive, 10)
}

// TestHealthIsAFunctionOfItsInputsOnly generates inputs and holds three things:
// the same inputs give the same health, however often and whenever it is
// asked; a copy of the inputs gives it too and the call leaves its arguments
// as they were; and the history in any order gives it, since the entries carry
// their numbers. No clock is passed and none is read, so nothing else can move
// it (S57).
func TestHealthIsAFunctionOfItsInputsOnly(t *testing.T) {
	t.Parallel()
	for seed := range uint64(300) {
		rng := configtest.NewDraw(seed)
		truth, grid, book, history, date := generatedHealth(rng)
		before := fmt.Sprintf("%#v|%#v|%#v|%#v", truth, grid, book, history)
		first := release.HealthOf(truth, grid, book, history, date)
		if again := release.HealthOf(truth, grid, book, history, date); !reflect.DeepEqual(first, again) {
			t.Fatalf("seed %d: the same inputs gave two healths", seed)
		}
		if after := fmt.Sprintf("%#v|%#v|%#v|%#v", truth, grid, book, history); after != before {
			t.Fatalf("seed %d: Health changed its arguments", seed)
		}
		shuffled := slices.Clone(history)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if got := release.HealthOf(truth, grid, book, shuffled, date); !reflect.DeepEqual(first, got) {
			t.Fatalf("seed %d: the order of the history entries moved the health", seed)
		}
		for _, n := range first.Sets[0].Numbers {
			if (n.Value == nil) == (n.Reason == "") {
				t.Fatalf("seed %d: %s has value %v and reason %q: exactly one", seed, n.Name, n.Value, n.Reason)
			}
		}
	}
}

func generatedHealth(rng *configtest.Draw) (release.HealthTruth, model.ProofGrid, model.Book, []model.HistoryEntry, string) {
	statuses := []model.Status{model.Proposed, model.Trial, model.Active, model.Retired}
	var book model.Book
	var truth release.HealthTruth
	var history []model.HistoryEntry
	n := rng.IntN(8)
	for i := range n {
		id := fmt.Sprintf("p.c.%d", i+1)
		r := healthRule(id, statuses[rng.IntN(4)], fmt.Sprintf("2026-%02d-15", 1+rng.IntN(12)), rng.IntN(2) == 0)
		book.Rules = append(book.Rules, r)
		truth.Coverage.Rules = append(truth.Coverage.Rules, model.CoverRule{Rule: r.ID, Held: rng.IntN(2) == 0, Entries: slices.Repeat([]string{"t k"}, rng.IntN(2))})
		if rng.IntN(2) == 0 {
			truth.Held = append(truth.Held, model.Held{Rule: r.ID, Standing: model.StandingPlanned, Marks: []model.Mark{model.MarkBlocked}})
		}
		history = append(history,
			model.HistoryEntry{Number: 2*i + 1, Entity: "rule:" + id, After: model.Lifecycle{Status: model.Proposed}, When: fmt.Sprintf("2026-%02d-%02dT10:00:00Z", 1+rng.IntN(6), 1+rng.IntN(28))},
			model.HistoryEntry{Number: 2*i + 2, Entity: "rule:" + id, Decision: []string{"", "d"}[rng.IntN(2)], After: model.Lifecycle{Status: model.Active}, When: fmt.Sprintf("2026-%02d-%02dT10:00:00Z", 7+rng.IntN(5), 1+rng.IntN(28))})
	}
	for range rng.IntN(5) {
		truth.Coverage.Entries = append(truth.Coverage.Entries, model.CoverEntry{Rules: slices.Repeat([]model.RuleID{"p.c.1"}, rng.IntN(2))})
	}
	var grid model.ProofGrid
	results := model.Truths()
	for range rng.IntN(6) {
		grid.Cells = append(grid.Cells, model.Cell{Result: results[rng.IntN(len(results))]})
	}
	return truth, grid, book, history, fmt.Sprintf("2026-%02d-%02d", 1+rng.IntN(12), 1+rng.IntN(28))
}

// TestAnIncompleteGridHasNoPassRate: every cell left passed, and others were
// left out.
// Risk: a release claiming a full pass rate over half its proofs.
func TestAnIncompleteGridHasNoPassRate(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{healthRule("a.b.1", model.Active, "", false)}}
	h := release.HealthOf(release.HealthTruth{}, model.ProofGrid{Cells: []model.Cell{{Result: model.TruthPass}}}, book, nil, "2026-11-07")
	for _, n := range h.Sets[0].Numbers {
		if n.Name == release.HealthProofPassRate && (n.Value != nil || n.Reason != model.HealthStaleProof) {
			t.Errorf("proof-pass-rate = %+v, want no value", n)
		}
	}
}

// TestTheResolvedSetMeasuresWhatAReleaseHolds (S54): of the resolved chain the
// four numbers that come from rules, coverage and proof are the ones a rulebook
// of the same rules has, and the three that come from the history have no value
// and say so. Risk: the overlay's part of the history is counted for both layers.
func TestTheResolvedSetMeasuresWhatAReleaseHolds(t *testing.T) {
	t.Parallel()
	unread := []string{release.HealthCompleteness, release.HealthAttentionSize, release.HealthDaysToActive}
	for seed := range uint64(300) {
		truth, grid, book, history, date := generatedHealth(configtest.NewDraw(seed))
		truth.ProofComplete = seed%2 == 0
		one, set := release.HealthOf(truth, grid, book, history, date).Sets[0], release.ResolvedHealthOf(truth, grid, book, date)
		if !set.Resolved || set.Label != release.HealthLabelResolved || set.NoRules != one.NoRules || len(set.Numbers) != len(one.Numbers) {
			t.Fatalf("seed %d: the set is %+v; want the resolved one of %d numbers", seed, set, len(one.Numbers))
		}
		for i, n := range set.Numbers {
			want := one.Numbers[i]
			if !one.NoRules && slices.Contains(unread, n.Name) {
				want = release.HealthNumber{Name: want.Name, Reason: model.HealthNoHistory}
			}
			if !reflect.DeepEqual(n, want) {
				t.Fatalf("seed %d: %s is %+v, want %+v", seed, want.Name, n, want)
			}
		}
	}
}
