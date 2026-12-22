package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// standings is what the view says of the rules, over the store main wires.
func standings(t *testing.T, rules []model.Rule, grid model.Grid, chain model.Chain) ([]model.Held, error) {
	t.Helper()
	return coreapi.Standings(t.Context(), shutWorld(t).Store, rules, grid, chain)
}

// bind is a binding of the given rung that names pair n; each rung and pair
// is its own binding.
func bind(rung model.Rung, pair int) model.Binding {
	return model.Binding{Tool: "lint", Key: fmt.Sprintf("k%d.%d", rung, pair), Rung: rung, Pair: pair}
}

// offBind is b switched off, with a reason: it holds nothing.
func offBind(b model.Binding) model.Binding {
	b.Severity, b.Reason = model.SeverityOff, "switched off"
	return b
}

func rule(id string, st model.Status, s model.Strength, bs ...model.Binding) model.Rule {
	r := model.Rule{ID: model.RuleID(id), Status: st, Strength: s, Bindings: bs}
	r.Pairs = []model.Pair{{Number: 1}}
	return r
}

// cells is the grid saying t of the bindings of r at the given places.
func cells(r model.Rule, t model.Truth, at ...int) model.Grid {
	g := model.Grid{}
	for _, i := range at {
		g[r.Bindings[i].Ref(r.ID)] = t
	}
	return g
}

// TestAStandingSaysWhatSpec17PrintsForEachCase: every row of spec 17.2 and the
// examples of 17.3, one case each. pass and fail are the places of the
// bindings the grid says pass and fail; the others are not run.
func TestAStandingSaysWhatSpec17PrintsForEachCase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		r          model.Rule
		pass, fail []int
		want       string
	}{
		{"proposed", rule("a.b.1", model.Proposed, model.Must, bind(1, 0)), nil, nil, "proposed"},
		{"retired", rule("a.b.1", model.Retired, model.Must, bind(1, 0)), []int{0}, nil, "retired"},
		{"enforced", rule("a.b.1", model.Active, model.Must, bind(1, 0)), []int{0}, nil, "enforced"},
		{"enforced at rung 0", rule("a.b.1", model.Active, model.Should, bind(0, 0)), []int{0}, nil, "enforced"},
		{"enforced at rung 5", rule("a.b.1", model.Active, model.May, bind(5, 0)), []int{0}, nil, "enforced"},
		{"enforced, trial", rule("a.b.1", model.Trial, model.Must, bind(2, 0)), []int{0}, nil, "enforced, trial"},
		{"reviewed", rule("a.b.1", model.Active, model.Must, bind(6, 1)), nil, nil, "reviewed"},
		{"reviewed, trial", rule("a.b.1", model.Trial, model.Must, bind(6, 1)), nil, nil, "reviewed, trial"},
		{"enforced beats reviewed", rule("a.b.1", model.Active, model.Must, bind(6, 1), bind(1, 0)), []int{1}, nil, "enforced"},
		{"planned, no binding", rule("a.b.1", model.Active, model.Must), nil, nil, "planned"},
		{"planned, should", rule("a.b.1", model.Active, model.Should), nil, nil, "planned"},
		{"planned, trial", rule("a.b.1", model.Trial, model.Must), nil, nil, "planned, trial"},
		{"planned, unproven: not run", rule("a.b.1", model.Active, model.Must, bind(1, 0)), nil, nil, "planned, unproven"},
		{"planned, unproven: failed", rule("a.b.1", model.Active, model.Must, bind(1, 0)), nil, []int{0}, "planned, unproven"},
		{"planned, unproven: no pair at rung 6", rule("a.b.1", model.Active, model.Must, bind(6, 9)), nil, nil, "planned, unproven"},
		{"planned, trial, unproven", rule("a.b.1", model.Trial, model.Must, bind(1, 0)), nil, nil, "planned, trial, unproven"},
		{"advisory", rule("a.b.1", model.Active, model.May), nil, nil, "advisory"},
		{"advisory, unproven", rule("a.b.1", model.Active, model.May, bind(1, 0)), nil, []int{0}, "advisory, unproven"},
		{"planned, only off", rule("a.b.1", model.Active, model.Must, offBind(bind(1, 0))), nil, nil, "planned"},
		{"advisory, only off", rule("a.b.1", model.Active, model.May, offBind(bind(1, 0))), nil, nil, "advisory"},
		{"enforced beside an off one", rule("a.b.1", model.Active, model.Must, offBind(bind(1, 0)), bind(2, 0)), []int{1}, nil, "enforced"},
		{"enforced with one failing binding", rule("a.b.1", model.Active, model.Must, bind(1, 0), bind(2, 0)), []int{1}, []int{0}, "enforced, unproven"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			grid := merge(cells(c.r, model.TruthPass, c.pass...), cells(c.r, model.TruthFail, c.fail...))
			got, err := standings(t, []model.Rule{c.r}, grid, model.Chain{})
			if err != nil || len(got) != 1 {
				t.Fatalf("standings = %v, %v", got, err)
			}
			if got[0].String() != c.want {
				t.Errorf("got %q, want %q", got[0], c.want)
			}
		})
	}
}

// TestAStatusAndStrengthThatCannotBeHeldAreRefusedWhateverTheGridSays: a trial
// on a may (with no binding, and with a passing one), a status that is none of
// the four and a strength that is none of the three are refused, each by
// name, with or without proof.
func TestAStatusAndStrengthThatCannotBeHeldAreRefusedWhateverTheGridSays(t *testing.T) {
	t.Parallel()
	proven := rule("a.b.1", model.Trial, model.May, bind(1, 0))
	book := model.Book{Rules: []model.Rule{
		rule("a.b.1", model.Trial, model.May),
		proven,
		rule("a.b.2", model.Active, model.Must),
		rule("a.b.3", "typed", model.Must),
		rule("a.b.4", model.Active, "maybe"),
	}}
	for name, grid := range map[string]model.Grid{"empty": nil, "passing": cells(proven, model.TruthPass, 0)} {
		got, err := standings(t, book.Rules, grid, model.Chain{})
		if err == nil {
			t.Fatalf("%s grid: no error", name)
		}
		for _, id := range []string{"a.b.1", "a.b.3", "a.b.4"} {
			if !strings.Contains(err.Error(), id) {
				t.Errorf("%s grid: %s is not named in %v", name, id, err)
			}
		}
		if len(got) != 0 || strings.Contains(err.Error(), "a.b.2") {
			t.Errorf("%s grid: rows = %v and %v, want no row and a.b.2 not named", name, got, err)
		}
	}
}

// TestAPassRecordedForOneBindingDoesNotCarryToAnotherAfterAnUnbindOrAReorder:
// a cell names the binding it proved by what decides it, so a binding that
// moves into its place reads as not run, and a binding that changed loses
// its pass.
func TestAPassRecordedForOneBindingDoesNotCarryToAnotherAfterAnUnbindOrAReorder(t *testing.T) {
	t.Parallel()
	proven := model.Binding{Tool: "lint", Key: "proven-entry", Rung: 1}
	never := model.Binding{Tool: "other", Key: "never-proven", Rung: 1}
	before := rule("a.b.1", model.Active, model.Must, proven, never)
	grid := cells(before, model.TruthPass, 0)
	held := func(r model.Rule) string {
		got, err := standings(t, []model.Rule{r}, grid, model.Chain{})
		if err != nil || len(got) != 1 {
			t.Fatalf("standings = %v, %v", got, err)
		}
		return got[0].String()
	}
	if got := held(before); got != "enforced, unproven" {
		t.Fatalf("before: %q", got)
	}
	if got := held(rule("a.b.1", model.Active, model.Must, never)); got != "planned, unproven" {
		t.Errorf("after unbinding the proven one, the grid kept: %q, want planned, unproven", got)
	}
	if got := held(rule("a.b.1", model.Active, model.Must, never, proven)); got != "enforced, unproven" {
		t.Errorf("after a reorder: %q, want enforced, unproven", got)
	}
	changed := proven
	changed.Value = "stricter"
	if got := held(rule("a.b.1", model.Active, model.Must, changed)); got != "planned, unproven" {
		t.Errorf("after the binding changed: %q, want planned, unproven", got)
	}
	remedied := proven
	remedied.Remedy = "fix it" // display only: the proof stands
	if got := held(rule("a.b.1", model.Active, model.Must, remedied)); got != "enforced" {
		t.Errorf("after only the remedy changed: %q, want enforced", got)
	}
}

// TestAnOpenConflictsBindingIsBlocked: a rule whose only binding is in an open
// conflict reads "planned, blocked", one with another proven binding "enforced,
// blocked", and a resolved conflict blocks nothing. The plant is the chain left
// empty.
func TestAnOpenConflictsBindingIsBlocked(t *testing.T) {
	t.Parallel()
	a := rule("a.b.1", model.Active, model.Must, bind(1, 0))
	b := rule("a.b.2", model.Active, model.Must, bind(2, 0), bind(3, 0))
	grid := merge(cells(a, model.TruthPass, 0), cells(b, model.TruthPass, 0, 1))
	open := model.Conflict{Sides: []model.ConflictSide{{Ref: a.Bindings[0].Ref(a.ID)}, {Ref: b.Bindings[0].Ref(b.ID)}}}
	resolved := open
	resolved.Winner = b.ID
	for _, c := range []struct {
		name      string
		conflicts []model.Conflict
		want      string
	}{
		{"open", []model.Conflict{open}, "[planned, blocked enforced, blocked]"},
		{"the plant, an empty chain", nil, "[enforced enforced]"},
		{"resolved", []model.Conflict{resolved}, "[enforced enforced]"},
	} {
		got, err := standings(t, []model.Rule{a, b}, grid, model.Chain{Conflicts: c.conflicts})
		if err != nil || fmt.Sprint(got) != c.want {
			t.Errorf("%s: %v, %v, want %s", c.name, got, err, c.want)
		}
	}
}

// randomRule builds one rule from the generator.
func randomRule(rng *configtest.Draw, id string) (model.Rule, model.Grid) {
	r := model.Rule{
		ID:       model.RuleID(id),
		Status:   model.Statuses()[rng.IntN(4)],
		Strength: model.Strengths()[rng.IntN(3)],
		Pairs:    []model.Pair{{Number: 1}},
	}
	g := model.Grid{}
	for range rng.IntN(4) {
		r.Bindings = append(r.Bindings, bind(model.Rung(rng.IntN(7)), rng.IntN(3)))
		g[r.Bindings[len(r.Bindings)-1].Ref(r.ID)] = model.Truths()[rng.IntN(4)]
	}
	return r, g
}

func merge(a, b model.Grid) model.Grid {
	out := model.Grid{}
	maps.Copy(out, a)
	maps.Copy(out, b)
	return out
}

// heldRules are n generated rules that have a standing, with their grid.
func heldRules(rng *configtest.Draw, n int) ([]model.Rule, model.Grid) {
	var rules []model.Rule
	grid := model.Grid{}
	for len(rules) < n {
		r, g := randomRule(rng, fmt.Sprintf("p.c.%d", len(rules)+1))
		if r.Status == model.Trial && r.Strength == model.May {
			continue
		}
		rules = append(rules, r)
		grid = merge(grid, g)
	}
	return rules, grid
}

// said is what the view says of each rule, by rule.
func said(t *testing.T, rules []model.Rule, grid model.Grid) map[model.RuleID]string {
	t.Helper()
	got, err := standings(t, rules, grid, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	by := map[model.RuleID]string{}
	for _, h := range got {
		by[h.Rule] = h.String()
	}
	return by
}

// TestStandingIsAFunctionOfTheRulesOwnStatusBindingsAndCells (property): for
// generated rules, a rule's row is the same alone, among others, and in any
// order, and retiring it changes that row and no other.
func TestStandingIsAFunctionOfTheRulesOwnStatusBindingsAndCells(t *testing.T) {
	t.Parallel()
	rules, grid := heldRules(configtest.NewDraw(185), 300)
	all := said(t, rules, grid)
	reversed := slices.Clone(rules)
	slices.Reverse(reversed)
	if got := said(t, reversed, grid); !maps.Equal(got, all) {
		t.Errorf("the order of the rules moved a row")
	}
	for _, r := range rules[:20] {
		if got := said(t, []model.Rule{r}, grid)[r.ID]; got != all[r.ID] {
			t.Errorf("%s alone %q, among others %q", r.ID, got, all[r.ID])
		}
	}
	retired := slices.Clone(rules)
	for i := 0; i < len(retired); i += 7 {
		retired[i].Status = model.Retired
	}
	for i, got := range retired {
		want := all[got.ID]
		if i%7 == 0 {
			want = "retired"
		}
		if after := said(t, retired, grid)[got.ID]; after != want {
			t.Fatalf("%s stands %q after others retired, want %q", got.ID, after, want)
		}
	}
}

// TestUnprovenIsNeverEnforced (property): a rule whose grid names none of its
// bindings, with no rung-6 binding whose pair exists, is never enforced or
// reviewed, and a grid kept from other bindings proves none of them.
func TestUnprovenIsNeverEnforced(t *testing.T) {
	t.Parallel()
	rng := configtest.NewDraw(1850)
	rules, _ := heldRules(rng, 300)
	_, stale := heldRules(rng, 300) // a grid of other bindings, all of them possibly pass
	for _, r := range rules {
		for i := range r.Bindings {
			if r.Bindings[i].Rung == model.MaxRung {
				r.Bindings[i].Pair = 7 // no such pair
			}
			r.Bindings[i].Tool = "never-run" // none of the stale grid's bindings
		}
	}
	got, err := standings(t, rules, stale, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	for i, h := range got {
		if h.Standing == model.StandingEnforced || h.Standing == model.StandingReviewed {
			t.Fatalf("%v is %s with nothing proven", rules[i].Bindings, h)
		}
	}
}

// TestAddingABindingNeverTakesAStandingAway (property): a binding added to any
// rule leaves an enforced or reviewed rule one of the two.
func TestAddingABindingNeverTakesAStandingAway(t *testing.T) {
	t.Parallel()
	rng := configtest.NewDraw(18500)
	rules, grid := heldRules(rng, 300)
	held := func(h model.Held) bool {
		return h.Standing == model.StandingEnforced || h.Standing == model.StandingReviewed
	}
	before, err := standings(t, rules, grid, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range rules {
		more := bind(model.Rung(rng.IntN(7)), 1)
		more.Key = "extra"
		rules[i].Bindings = append(slices.Clone(rules[i].Bindings), more)
		if rng.IntN(2) == 0 {
			grid[more.Ref(rules[i].ID)] = model.TruthPass
		}
	}
	after, err := standings(t, rules, grid, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range before {
		if held(before[i]) && !held(after[i]) {
			t.Fatalf("%s fell from %s to %s", before[i].Rule, before[i], after[i])
		}
	}
}

// TestTheFixtureBookStandsAsItsGoldenCounts: the standings of a fixture
// rulebook that has every kind of rule, counted. testdata/standings.golden is
// written by a person who reads it and never by this test.
func TestTheFixtureBookStandsAsItsGoldenCounts(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		rule("f.a.1", model.Proposed, model.Must),
		rule("f.a.2", model.Active, model.Must, bind(1, 0)),
		rule("f.a.3", model.Trial, model.Must, bind(2, 0)),
		rule("f.a.4", model.Active, model.Must, bind(6, 1)),
		rule("f.a.5", model.Active, model.Must),
		rule("f.a.6", model.Active, model.Should, bind(1, 0)),
		rule("f.a.7", model.Active, model.May),
		rule("f.a.8", model.Retired, model.Must),
	}
	grid := merge(merge(cells(rules[1], model.TruthPass, 0), cells(rules[2], model.TruthPass, 0)), cells(rules[5], model.TruthFail, 0))
	rows, err := standings(t, rules, grid, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[model.Standing]int{}
	marks := map[model.Mark]int{}
	for _, h := range rows {
		counts[h.Standing]++
		for _, m := range h.Marks {
			marks[m]++
		}
	}
	var got strings.Builder
	for _, s := range model.Standings() {
		fmt.Fprintf(&got, "%-9s %d\n", s, counts[s])
	}
	for _, m := range model.Marks() {
		fmt.Fprintf(&got, "mark %-8s %d\n", m, marks[m])
	}
	b, err := os.ReadFile("testdata/standings.golden")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(b) {
		t.Errorf("the counts differ from testdata/standings.golden; got:\n%s", got.String())
	}
}
