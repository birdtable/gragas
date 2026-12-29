package internal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// standingViewer answers the standing and the marks of rules as
// link.StandingQuery gives them on a database of its own: the query binds every
// row it reads.
func standingViewer(t *testing.T) func(model.Book, model.Grid, model.Chain) ([]model.Held, error) {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return func(book model.Book, grid model.Grid, chain model.Chain) ([]model.Held, error) {
		q, params, refused := link.StandingQuery(book.Rules, grid, chain)
		got, err := standingSelect(t.Context(), db, q, params)
		if err != nil {
			t.Fatal(err)
		}
		held, err := link.HeldRows(book.Rules, got)
		if err != nil {
			t.Fatal(err)
		}
		return held, refused
	}
}

// standingSelect is the rows of one query of six columns.
func standingSelect(ctx context.Context, db *sql.DB, query string, params []any) (out model.StoreRows, err error) {
	rows, err := db.QueryContext(ctx, query, params...)
	if err != nil {
		return out, fmt.Errorf("query the standing: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		row := make([]any, 6)
		into := make([]any, len(row))
		for i := range row {
			into[i] = &row[i]
		}
		if err := rows.Scan(into...); err != nil {
			return out, fmt.Errorf("scan the standing: %w", err)
		}
		out.Rows = append(out.Rows, row)
	}
	return out, rows.Err()
}

// bind is a binding of the given rung that names pair n; each rung and pair
// is its own binding.
func standingCaseBinding(rung model.Rung, pair int) model.Binding {
	return model.Binding{Tool: "lint", Key: fmt.Sprintf("k%d.%d", rung, pair), Rung: rung, Pair: pair}
}

// offBind is b switched off, with a reason: it holds nothing.
func standingOffBind(b model.Binding) model.Binding {
	b.Severity, b.Reason = model.SeverityOff, "switched off"
	return b
}

// at is b reporting at the severity s.
func standingAt(s model.Severity, b model.Binding) model.Binding {
	b.Severity = s
	return b
}

func standingRule(id string, st model.Status, s model.Strength, bs ...model.Binding) model.Rule {
	r := model.Rule{ID: model.RuleID(id), Status: st, Strength: s, Bindings: bs}
	r.Pairs = []model.Pair{{Number: 1}}
	return r
}

// cells is the grid saying t of the bindings of r at the given places.
func standingCells(r model.Rule, t model.Truth, at ...int) model.Grid {
	g := model.Grid{}
	for _, i := range at {
		g[r.Bindings[i].Ref(r.ID)] = t
	}
	return g
}

// TestTheStandingViewSaysWhatSpec17PrintsForEachCase: every row of spec 17.2 and the
// examples of 17.3, one case each. pass and fail are the places of the
// bindings the grid says pass and fail; the others are not run.
func TestTheStandingViewSaysWhatSpec17PrintsForEachCase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		r          model.Rule
		pass, fail []int
		want       string
	}{
		{"proposed", standingRule("a.b.1", model.Proposed, model.Must, standingCaseBinding(1, 0)), nil, nil, "proposed"},
		{"retired", standingRule("a.b.1", model.Retired, model.Must, standingCaseBinding(1, 0)), []int{0}, nil, "retired"},
		{"enforced", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(1, 0)), []int{0}, nil, "enforced"},
		{"enforced at rung 0", standingRule("a.b.1", model.Active, model.Should, standingCaseBinding(0, 0)), []int{0}, nil, "enforced"},
		{"enforced at rung 5", standingRule("a.b.1", model.Active, model.May, standingCaseBinding(5, 0)), []int{0}, nil, "enforced"},
		{"enforced, trial", standingRule("a.b.1", model.Trial, model.Must, standingCaseBinding(2, 0)), []int{0}, nil, "enforced, trial"},
		{"reviewed", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(6, 1)), nil, nil, "reviewed"},
		{"reviewed, trial", standingRule("a.b.1", model.Trial, model.Must, standingCaseBinding(6, 1)), nil, nil, "reviewed, trial"},
		{"enforced beats reviewed", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(6, 1), standingCaseBinding(1, 0)), []int{1}, nil, "enforced"},
		{"planned, no binding", standingRule("a.b.1", model.Active, model.Must), nil, nil, "planned"},
		{"planned, should", standingRule("a.b.1", model.Active, model.Should), nil, nil, "planned"},
		{"planned, trial", standingRule("a.b.1", model.Trial, model.Must), nil, nil, "planned, trial"},
		{"planned, unproven: not run", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(1, 0)), nil, nil, "planned, unproven"},
		{"planned, unproven: failed", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(1, 0)), nil, []int{0}, "planned, unproven"},
		{"planned, unproven: no pair at rung 6", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(6, 9)), nil, nil, "planned, unproven"},
		{"planned, trial, unproven", standingRule("a.b.1", model.Trial, model.Must, standingCaseBinding(1, 0)), nil, nil, "planned, trial, unproven"},
		{"advisory", standingRule("a.b.1", model.Active, model.May), nil, nil, "advisory"},
		{"advisory, unproven", standingRule("a.b.1", model.Active, model.May, standingCaseBinding(1, 0)), nil, []int{0}, "advisory, unproven"},
		{"planned, only off", standingRule("a.b.1", model.Active, model.Must, standingOffBind(standingCaseBinding(1, 0))), nil, nil, "planned"},
		{"advisory, only off", standingRule("a.b.1", model.Active, model.May, standingOffBind(standingCaseBinding(1, 0))), nil, nil, "advisory"},
		{"enforced beside an off one", standingRule("a.b.1", model.Active, model.Must, standingOffBind(standingCaseBinding(1, 0)), standingCaseBinding(2, 0)), []int{1}, nil, "enforced"},
		{"enforced with one failing binding", standingRule("a.b.1", model.Active, model.Must, standingCaseBinding(1, 0), standingCaseBinding(2, 0)), []int{1}, []int{0}, "enforced, unproven"},
		{"planned, warns", standingRule("a.b.1", model.Active, model.Must, standingAt(model.SeverityWarning, standingCaseBinding(1, 0))), []int{0}, nil, "planned, warns"},
		{"planned, warns: info", standingRule("a.b.1", model.Active, model.Must, standingAt(model.SeverityInfo, standingCaseBinding(1, 0))), []int{0}, nil, "planned, warns"},
		{"reviewed, warns", standingRule("a.b.1", model.Active, model.Must, standingAt(model.SeverityWarning, standingCaseBinding(1, 0)), standingCaseBinding(6, 1)), []int{0}, nil, "reviewed, warns"},
		{"enforced beside a warning", standingRule("a.b.1", model.Active, model.Must, standingAt(model.SeverityWarning, standingCaseBinding(1, 0)), standingAt(model.SeverityError, standingCaseBinding(2, 0))), []int{0, 1}, nil, "enforced"},
		{"a warning unproven does not warn", standingRule("a.b.1", model.Active, model.Must, standingAt(model.SeverityWarning, standingCaseBinding(1, 0))), nil, nil, "planned, unproven"},
		{"a warning holds a trial", standingRule("a.b.1", model.Trial, model.Must, standingAt(model.SeverityWarning, standingCaseBinding(1, 0))), []int{0}, nil, "enforced, trial"},
		{"a warning holds a should", standingRule("a.b.1", model.Active, model.Should, standingAt(model.SeverityWarning, standingCaseBinding(1, 0))), []int{0}, nil, "enforced"},
		{"a warning holds a may", standingRule("a.b.1", model.Active, model.May, standingAt(model.SeverityInfo, standingCaseBinding(1, 0))), []int{0}, nil, "enforced"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			grid := standingMerge(standingCells(c.r, model.TruthPass, c.pass...), standingCells(c.r, model.TruthFail, c.fail...))
			got, err := standingViewer(t)(model.Book{Rules: []model.Rule{c.r}}, grid, model.Chain{})
			if err != nil || len(got) != 1 {
				t.Fatalf("view = %v, %v", got, err)
			}
			if got[0].String() != c.want {
				t.Errorf("got %q, want %q", got[0], c.want)
			}
		})
	}
}

// TestAStatusAndStrengthThatCannotBeHeldAreRefusedWhateverTheGridSays: a trial
// on a may (with no binding, and with a passing one), a status that is none of
// the four and a strength that is none of the three have no row, with or
// without proof; the others still do.
func TestAStatusAndStrengthThatCannotBeHeldAreRefusedWhateverTheGridSays(t *testing.T) {
	t.Parallel()
	proven := standingRule("a.b.1", model.Trial, model.May, standingCaseBinding(1, 0))
	book := model.Book{Rules: []model.Rule{
		standingRule("a.b.1", model.Trial, model.May),
		proven,
		standingRule("a.b.2", model.Active, model.Must),
		standingRule("a.b.3", "typed", model.Must),
		standingRule("a.b.4", model.Active, "maybe"),
	}}
	for name, grid := range map[string]model.Grid{"empty": nil, "passing": standingCells(proven, model.TruthPass, 0)} {
		got, err := standingViewer(t)(book, grid, model.Chain{})
		if err == nil {
			t.Fatalf("%s grid: no error", name)
		}
		for _, id := range []string{"a.b.1", "a.b.3", "a.b.4"} {
			if !strings.Contains(err.Error(), id) {
				t.Errorf("%s grid: %s is not named in %v", name, id, err)
			}
		}
		if len(got) != 1 || got[0].Rule != "a.b.2" {
			t.Errorf("%s grid: rows = %v, want only a.b.2", name, got)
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
	before := standingRule("a.b.1", model.Active, model.Must, proven, never)
	grid := standingCells(before, model.TruthPass, 0)
	view := standingViewer(t)
	held := func(r model.Rule) string {
		got, err := view(model.Book{Rules: []model.Rule{r}}, grid, model.Chain{})
		if err != nil || len(got) != 1 {
			t.Fatalf("view = %v, %v", got, err)
		}
		return got[0].String()
	}
	if got := held(before); got != "enforced, unproven" {
		t.Fatalf("before: %q", got)
	}
	if got := held(standingRule("a.b.1", model.Active, model.Must, never)); got != "planned, unproven" {
		t.Errorf("after unbinding the proven one, the grid kept: %q, want planned, unproven", got)
	}
	if got := held(standingRule("a.b.1", model.Active, model.Must, never, proven)); got != "enforced, unproven" {
		t.Errorf("after a reorder: %q, want enforced, unproven", got)
	}
	changed := proven
	changed.Value = "stricter"
	if got := held(standingRule("a.b.1", model.Active, model.Must, changed)); got != "planned, unproven" {
		t.Errorf("after the binding changed: %q, want planned, unproven", got)
	}
	remedied := proven
	remedied.Remedy = "fix it" // display only: the proof stands
	if got := held(standingRule("a.b.1", model.Active, model.Must, remedied)); got != "enforced" {
		t.Errorf("after only the remedy changed: %q, want enforced", got)
	}
}

// randomRule builds one rule from the generator.
func standingRandomRule(rng *configtest.Draw, id string) (model.Rule, model.Grid) {
	r := model.Rule{
		ID:       model.RuleID(id),
		Status:   model.Statuses()[rng.IntN(4)],
		Strength: model.Strengths()[rng.IntN(3)],
		Pairs:    []model.Pair{{Number: 1}},
	}
	g := model.Grid{}
	for range rng.IntN(4) {
		r.Bindings = append(r.Bindings, standingCaseBinding(model.Rung(rng.IntN(7)), rng.IntN(3)))
		g[r.Bindings[len(r.Bindings)-1].Ref(r.ID)] = model.Truths()[rng.IntN(4)]
	}
	return r, g
}

func standingMerge(a, b model.Grid) model.Grid {
	out := model.Grid{}
	maps.Copy(out, a)
	maps.Copy(out, b)
	return out
}

// TestStandingIsAFunctionOfTheRulesOwnStatusBindingsAndCells (property): for
// generated rules, a rule's row is the same alone, among others, and in any
// order, and retiring it changes that row and no other.
func TestStandingIsAFunctionOfTheRulesOwnStatusBindingsAndCells(t *testing.T) {
	t.Parallel()
	rng := configtest.NewDraw(185)
	view := standingViewer(t)
	for n := range 300 {
		var rules []model.Rule
		grid := model.Grid{}
		for i := range 1 + rng.IntN(6) {
			r, g := standingRandomRule(rng, fmt.Sprintf("p.c.%d", i+1))
			rules = append(rules, r)
			grid = standingMerge(grid, g)
		}
		all, _ := view(model.Book{Rules: rules}, grid, model.Chain{})
		byRule := map[model.RuleID]string{}
		for _, h := range all {
			byRule[h.Rule] = h.String()
		}
		for _, r := range rules {
			alone, _ := view(model.Book{Rules: []model.Rule{r}}, grid, model.Chain{})
			if (len(alone) == 1) != (byRule[r.ID] != "") || (len(alone) == 1 && alone[0].String() != byRule[r.ID]) {
				t.Fatalf("case %d: %s alone %v, among others %q", n, r.ID, alone, byRule[r.ID])
			}
		}
		// Retire one: only its row moves.
		k := rng.IntN(len(rules))
		retired := append([]model.Rule(nil), rules...)
		retired[k].Status = model.Retired
		after, _ := view(model.Book{Rules: retired}, grid, model.Chain{}) // a generated invalid rule has no row
		for _, h := range after {
			if h.Rule == rules[k].ID {
				if h.String() != "retired" {
					t.Fatalf("case %d: retired rule stands %q", n, h)
				}
			} else if want, ok := byRule[h.Rule]; ok && h.String() != want {
				t.Fatalf("case %d: retiring %s moved %s from %q to %q", n, rules[k].ID, h.Rule, want, h)
			}
		}
	}
}

// TestUnprovenIsNeverEnforced (property): a rule whose grid names none of its
// bindings, with no rung-6 binding whose pair exists, is never enforced or
// reviewed, and a grid kept from other bindings proves none of them.
func TestUnprovenIsNeverEnforced(t *testing.T) {
	t.Parallel()
	rng := configtest.NewDraw(1850)
	view := standingViewer(t)
	for n := range 300 {
		r, _ := standingRandomRule(rng, "p.c.1")
		_, stale := standingRandomRule(rng, "p.c.1") // a grid of other bindings, all of them possibly pass
		for i := range r.Bindings {
			if r.Bindings[i].Rung == model.MaxRung {
				r.Bindings[i].Pair = 7 // no such pair
			}
			r.Bindings[i].Tool = "never-run" // none of the stale grid's bindings
		}
		got, _ := view(model.Book{Rules: []model.Rule{r}}, stale, model.Chain{})
		if len(got) == 1 && (got[0].Standing == model.StandingEnforced || got[0].Standing == model.StandingReviewed) {
			t.Fatalf("case %d: %v is %s with nothing proven", n, r.Bindings, got[0])
		}
	}
}

// TestTheFixtureBookStandsAsItsGoldenCounts: the standings of a fixture
// rulebook that has every kind of rule, counted. testdata/standing.golden is
// written by a person who reads it and never by this test.
func TestTheFixtureBookStandsAsItsGoldenCounts(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		standingRule("f.a.1", model.Proposed, model.Must),
		standingRule("f.a.2", model.Active, model.Must, standingCaseBinding(1, 0)),
		standingRule("f.a.3", model.Trial, model.Must, standingCaseBinding(2, 0)),
		standingRule("f.a.4", model.Active, model.Must, standingCaseBinding(6, 1)),
		standingRule("f.a.5", model.Active, model.Must),
		standingRule("f.a.6", model.Active, model.Should, standingCaseBinding(1, 0)),
		standingRule("f.a.7", model.Active, model.May),
		standingRule("f.a.8", model.Retired, model.Must),
	}
	grid := standingMerge(standingMerge(standingCells(rules[1], model.TruthPass, 0), standingCells(rules[2], model.TruthPass, 0)), standingCells(rules[5], model.TruthFail, 0))
	rows, err := standingViewer(t)(model.Book{Rules: rules}, grid, model.Chain{})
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
	b, err := os.ReadFile("testdata/standing.golden")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(b) {
		t.Errorf("the counts differ from testdata/standing.golden; got:\n%s", got.String())
	}
}
