package release

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// names are the slugs of a set, in its order.
func names(s HealthSet) []model.HealthName {
	out := make([]model.HealthName, 0, len(s))
	for _, n := range s {
		out = append(out, n.Name)
	}
	return out
}

// order is S29's order, as the model gives it.
func order() []model.HealthName {
	var out []model.HealthName
	for _, d := range model.HealthDerivations() {
		out = append(out, d.Name)
	}
	return out
}

// TestARulebookWithNoRulesShowsNoRulesForEveryNumber: never a zero (S29,
// cli.output.9). Control: one rule makes the attention size a number.
func TestARulebookWithNoRulesShowsNoRulesForEveryNumber(t *testing.T) {
	t.Parallel()
	got := Health(HealthInputs{Date: "2026-11-07"})
	if !slices.Equal(names(got.Own), order()) {
		t.Fatalf("the set is %v, want %v", names(got.Own), order())
	}
	for _, n := range got.Own {
		if n.Value != nil || n.Unknown != model.HealthNoRules {
			t.Errorf("%s = %v, %q, want no value and %q", n.Name, n.Value, n.Unknown, model.HealthNoRules)
		}
	}
	if got.Resolved != nil {
		t.Errorf("a rulebook's release has a resolved set %v", got.Resolved)
	}
	one := Health(HealthInputs{Date: "2026-11-07", Book: model.Book{Rules: []model.Rule{{ID: "a.b.1", Status: model.Proposed}}}})
	if v := one.Own[5].Value; v == nil || *v != 0 {
		t.Errorf("control: the attention size of one proposed rule = %v, want 0", v)
	}
}

func TestARatioHasFourPlacesRoundedHalfToEven(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		num, den int
		want     float64
	}{{11, 13, 0.8462}, {3, 11, 0.2727}, {3, 4, 0.75}, {1, 3, 0.3333}, {2, 3, 0.6667}, {1, 20000, 0}, {3, 20000, 0.0002}, {0, 5, 0}, {5, 5, 1}} {
		got := ratio("x", c.num, c.den, "why")
		if got.Value == nil || *got.Value != c.want || got.Unknown != "" {
			t.Errorf("ratio(%d, %d) = %v, %q, want %v", c.num, c.den, got.Value, got.Unknown, c.want)
		}
	}
	if got := ratio("x", 0, 0, "why"); got.Value != nil || got.Unknown != "why" {
		t.Errorf("ratio(0, 0) = %v, %q, want unknown with its reason", got.Value, got.Unknown)
	}
}

// TestANumberWithNothingToCountIsUnknownWithAReason: each ratio's empty
// denominator, and a history with no proposed to active, is null with a
// reason, never 0 (cli.output.9).
func TestANumberWithNothingToCountIsUnknownWithAReason(t *testing.T) {
	t.Parallel()
	got := Health(HealthInputs{Date: "2026-11-07", Book: model.Book{Rules: []model.Rule{{ID: "a.b.1", Status: model.Proposed}}}})
	for i, n := range got.Own {
		if i == 5 {
			continue // the attention size is a count, always known
		}
		if n.Value != nil || n.Unknown == "" || n.Unknown == model.HealthNoRules {
			t.Errorf("%s = %v, %q, want unknown with a reason of its own", n.Name, n.Value, n.Unknown)
		}
	}
}

// TestTheHistoryAfterTheReleaseIsNotRead: a rule that went active after the
// release date counts in no median of it.
func TestTheHistoryAfterTheReleaseIsNotRead(t *testing.T) {
	t.Parallel()
	h := []model.HistoryEntry{
		{Entity: "rule:a.b.1", When: "2026-09-01T09:00:00Z", After: model.Lifecycle{Status: model.Proposed}},
		{Entity: "rule:a.b.1", When: "2026-09-10T23:59:59Z", After: model.Lifecycle{Status: model.Active}},
		{Entity: "rule:a.b.2", When: "2026-09-29T09:00:00Z", After: model.Lifecycle{Status: model.Proposed}},
		{Entity: "rule:a.b.2", When: "2026-10-02T09:00:00Z", After: model.Lifecycle{Status: model.Active}},
	}
	in := HealthInputs{Book: model.Book{Rules: []model.Rule{{ID: "a.b.1", Status: model.Active}}, History: h}}
	for date, want := range map[string]float64{"2026-09-30": 9, "2026-10-02": 3} {
		in.Date = date
		if v := Health(in).Own[6].Value; v == nil || *v != want {
			t.Errorf("the median at %s = %v, want %v", date, v, want)
		}
	}
	in.Date = "2026-09-02"
	if n := Health(in).Own[6]; n.Value != nil {
		t.Errorf("the median before any rule went active = %v, want unknown", *n.Value)
	}
}

// generated is a book and its inputs drawn from the seed: rules of every
// status, bindings whose truths are drawn, coverage and attention over them,
// and a history of dates.
func generated(seed uint64) HealthInputs {
	// xorshift: the same seed draws the same book. Its state must not be 0.
	state := (seed ^ 0x9e3779b97f4a7c15) | 1
	intN := func(k int) int {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		return int(state % uint64(k))
	}
	statuses := []model.Status{model.Proposed, model.Trial, model.Active, model.Retired}
	truths := model.Truths()
	in := HealthInputs{Date: fmt.Sprintf("2026-%02d-%02d", 1+intN(12), 1+intN(28)), Grid: model.Grid{}}
	in.Attention.Today = in.Date
	for i := range intN(12) {
		id := model.RuleID(fmt.Sprintf("a.b.%d", i+1))
		rule := model.Rule{ID: id, Status: statuses[intN(len(statuses))]}
		if intN(2) == 0 {
			rule.ReviewBy = fmt.Sprintf("2026-%02d-01", 1+intN(12))
		}
		if intN(2) == 0 {
			rule.Sources = []model.Citation{{}}
		}
		if intN(2) == 0 {
			rule.Pairs = []model.Pair{{}}
		}
		var rules []model.RuleID
		for k := range intN(3) {
			b := model.Binding{Tool: "t", Key: fmt.Sprintf("k%d", k)}
			rule.Bindings = append(rule.Bindings, b)
			if intN(4) > 0 {
				in.Grid[b.Ref(id)] = truths[intN(len(truths))]
			}
			rules = append(rules, id)
		}
		in.Coverage.Entries = append(in.Coverage.Entries, model.CoverEntry{Tool: "t", Entry: string(id), Rules: rules})
		if intN(3) == 0 {
			in.Attention.Items = append(in.Attention.Items, model.AttentionItem{Rule: id, Kind: model.AttentionKinds()[intN(len(model.AttentionKinds()))]})
		}
		for range intN(4) {
			in.Book.History = append(in.Book.History, model.HistoryEntry{Entity: "rule:" + string(id),
				When: fmt.Sprintf("2026-%02d-%02dT09:00:00Z", 1+intN(12), 1+intN(28)), Decision: []string{"", "d"}[intN(2)],
				After: model.Lifecycle{Status: statuses[intN(len(statuses))]}})
		}
		in.Book.Rules = append(in.Book.Rules, rule)
	}
	for range intN(3) {
		in.Coverage.Unmapped = append(in.Coverage.Unmapped, model.CoverUnmapped{Tool: "t", Entry: "u"})
	}
	return in
}

// healthIsAFunctionOfItsInputsOnly: the same inputs give the same set, the
// inputs are left as they were, the order of the rules changes nothing, and
// every number is S29's, a ratio in [0, 1] or unknown with a reason.
func healthIsAFunctionOfItsInputsOnly(t *testing.T, seed uint64) {
	t.Helper()
	in, again := generated(seed), generated(seed)
	got := Health(in)
	if !reflect.DeepEqual(in, again) {
		t.Fatalf("seed %d: Health changed its inputs", seed)
	}
	if second := Health(again); !reflect.DeepEqual(got, second) {
		t.Fatalf("seed %d: the same inputs gave %v, then %v", seed, got, second)
	}
	slices.Reverse(again.Book.Rules)
	if reversed := Health(again); !reflect.DeepEqual(got, reversed) {
		t.Fatalf("seed %d: the rules in reverse gave %v, want %v", seed, reversed, got)
	}
	if !slices.Equal(names(got.Own), order()) {
		t.Fatalf("seed %d: the set is %v, want %v", seed, names(got.Own), order())
	}
	for i, n := range got.Own {
		switch {
		case n.Value == nil && n.Unknown == "":
			t.Fatalf("seed %d: %s has neither a value nor a reason", seed, n.Name)
		case n.Value != nil && n.Unknown != "":
			t.Fatalf("seed %d: %s has a value and a reason", seed, n.Name)
		case n.Value != nil && i < 5 && (*n.Value < 0 || *n.Value > 1):
			t.Fatalf("seed %d: the ratio %s is %v", seed, n.Name, *n.Value)
		}
	}
}

// TestHealthIsAFunctionOfItsInputsOnlyOverGeneratedBooks (tests.generated.2):
// the property over two thousand generated books.
func TestHealthIsAFunctionOfItsInputsOnlyOverGeneratedBooks(t *testing.T) {
	t.Parallel()
	for seed := range uint64(2000) {
		healthIsAFunctionOfItsInputsOnly(t, seed)
	}
}

// FuzzHealthIsAFunctionOfItsInputsOnly is the same property over seeds the
// fuzzer picks.
func FuzzHealthIsAFunctionOfItsInputsOnly(f *testing.F) {
	for _, s := range []uint64{0, 1, 7, 1 << 40} {
		f.Add(s)
	}
	f.Fuzz(healthIsAFunctionOfItsInputsOnly)
}

// displayOnly are the fields of health's inputs that are display only, which
// health may not read (arch.ports.19): who made a history entry;
// a coverage row's entries, tool, entry text and members; an attention item's
// words; a rule's statement and reasoning. A history entry's When is display
// only in its type, and health reads it all the same: S57 makes the history's
// dates the authored input time to active is counted from.
func displayOnly() []string {
	return []string{"Who", "Dir", "Tool", "Entry", "Members", "Why", "Fix", "Statement", "Reasoning", "Message"}
}

// reads is each place src selects one of the display-only fields.
func reads(t *testing.T, name, src string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok && slices.Contains(displayOnly(), s.Sel.Name) {
			hits = append(hits, name+": ."+s.Sel.Name)
		}
		return true
	})
	return hits
}

// TestHealthReadsNoDisplayOnlyField: a person's words decide no number
// (arch.ports.19). Planted: a read of an attention item's why is found; the
// control, a read of its kind, is not.
func TestHealthReadsNoDisplayOnlyField(t *testing.T) {
	t.Parallel()
	if got := reads(t, "planted.go", "package p\nfunc f(i I) bool { return i.Why != \"\" }"); len(got) != 1 {
		t.Fatalf("a planted read of the why was found %d times, want 1", len(got))
	}
	if got := reads(t, "control.go", "package p\nfunc f(i I) bool { return i.Rule != \"\" }"); len(got) != 0 {
		t.Fatalf("control found %v", got)
	}
	src, err := os.ReadFile("health.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := reads(t, "health.go", string(src)); len(got) != 0 {
		t.Errorf("%v: health reads a field that is display only", got)
	}
}
