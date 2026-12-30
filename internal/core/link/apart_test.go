package link_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// apartBook is two rules that set one entry differently, and tags related as a
// rulebook relates them: a part implies its layer and each part it builds on,
// and code is of the base layer every project follows.
func apartBook(a, b model.Rule) model.Book {
	a.Bindings = []model.Binding{cfEntry("max", 1, model.SeverityError)}
	b.Bindings = []model.Binding{cfEntry("max", 2, model.SeverityError)}
	part := func(id string, implies ...string) model.VocabularyTag {
		return model.VocabularyTag{ID: id, Dimension: model.PartDimension, Implies: implies}
	}
	layer := func(id string) model.VocabularyTag { return model.VocabularyTag{ID: id, Dimension: "layer"} }
	return model.Book{Rules: []model.Rule{a, b}, Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{
		layer(model.BaseLayer), layer("other"),
		part("code", model.BaseLayer), part("web", "other"), part("ts", "other"), part("react", "other", "web", "ts"),
		part("service", "other"), part("server", "other"), part("store", "other"), part("postgres", "other", "store"),
	}}}
}

// TestTwoRulesThatApplyApartMaySetOneEntryTwoWays: the two stand where each
// applies somewhere the other doesn't, and conflict where they apply to the
// same or one lies wholly inside the other.
func TestTwoRulesThatApplyApartMaySetOneEntryTwoWays(t *testing.T) {
	t.Parallel()
	rule := func(id string, scope *model.RuleScope) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: model.Must, Scope: scope}
	}
	kinds := func(k ...string) *model.RuleScope { return &model.RuleScope{Kinds: k} }
	paths := func(p string) *model.RuleScope { return &model.RuleScope{Paths: []string{p}} }
	for name, c := range map[string]struct {
		a, b  model.Rule
		apart bool
	}{
		"react and server":            {rule("react.a.1", nil), rule("server.a.1", nil), true},
		"two kinds of one part":       {rule("server.a.1", kinds("library")), rule("server.a.2", kinds("service")), true},
		"the same":                    {rule("server.a.1", nil), rule("server.a.2", nil), false},
		"react lies inside ts":        {rule("ts.a.1", nil), rule("react.a.1", nil), false},
		"react and service":           {rule("react.a.1", nil), rule("service.a.1", nil), true},
		"postgres lies inside store":  {rule("store.a.1", nil), rule("postgres.a.1", nil), false},
		"all lies inside a base part": {rule("code.a.1", nil), rule("ts.a.1", nil), false},
		"a base part's kind holds":    {rule("code.a.1", kinds("library")), rule("ts.a.1", kinds("library")), false},
		"a base part's kind does not": {rule("code.a.1", kinds("library")), rule("server.a.1", kinds("service")), true},
		"a kind lies inside its part": {rule("server.a.1", nil), rule("server.a.2", kinds("library")), false},
		"one kind among two":          {rule("server.a.1", kinds("library", "service")), rule("server.a.2", kinds("service")), false},
		"paths are not judged apart":  {rule("server.a.1", paths("a/**")), rule("server.a.2", paths("b/**")), false},
		"parts and kinds cross":       {rule("react.a.1", nil), rule("server.a.1", kinds("library")), true},
	} {
		book := apartBook(c.a, c.b)
		chain := link.ChainOf(book, nil)
		if got := len(chain.Conflicts) == 0; got != c.apart {
			t.Errorf("%s: apart is %v, want %v: %+v", name, got, c.apart, chain.Conflicts)
			continue
		}
		if !c.apart {
			continue
		}
		by, _ := link.Shippable(book, chain, func(string) bool { return true },
			func(string) ([]model.TargetType, bool) { return []model.TargetType{"code"}, true })
		var got [][]model.RuleID
		for _, e := range by["lint"] {
			got = append(got, e.Rules)
		}
		if len(got) != 2 || slices.Equal(got[0], got[1]) || len(got[0]) != 1 || len(got[1]) != 1 {
			t.Errorf("%s: the entries are for %v, want one for each rule", name, got)
		}
	}
}

// TestADecidedPairOfRulesThatApplyApartStaysAsItWas: a decision still names
// the one value every project gets.
func TestADecidedPairOfRulesThatApplyApartStaysAsItWas(t *testing.T) {
	t.Parallel()
	a := model.Rule{ID: "react.a.1", Status: model.Active, Relations: &model.Relations{Conflicts: []model.RuleID{"server.a.1"}}}
	book := apartBook(a, model.Rule{ID: "server.a.1", Status: model.Active})
	book.Decisions = []model.Decision{{Slug: "d-1", Cites: &model.Cites{Bindings: []string{"react.a.1 lint max"}}}}
	chain := link.ChainOf(book, nil)
	if len(chain.Conflicts) != 1 || chain.Conflicts[0].Winner != "react.a.1" || len(chain.Apart) != 0 {
		t.Errorf("got %+v and apart %+v, want the decided conflict", chain.Conflicts, chain.Apart)
	}
}

// TestATrialRuleApartFromAnActiveOneLeavesItsStatement: the release keeps the
// statement the active rules hold, and none where they hold two or none.
func TestATrialRuleApartFromAnActiveOneLeavesItsStatement(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		a, b model.Status
		want []model.RuleID // whose statement stands
	}{
		"the trial is the second": {model.Active, model.Trial, []model.RuleID{"react.a.1"}},
		"the trial is the first":  {model.Trial, model.Active, []model.RuleID{"server.a.1"}},
		"both active":             {model.Active, model.Active, nil},
		"both trials":             {model.Trial, model.Trial, nil},
	} {
		book := apartBook(model.Rule{ID: "react.a.1", Status: c.a}, model.Rule{ID: "server.a.1", Status: c.b})
		by, notes := link.Shippable(book, link.ChainOf(book, nil), func(string) bool { return true },
			func(string) ([]model.TargetType, bool) { return []model.TargetType{"code"}, true })
		var got []model.RuleID
		for _, e := range by["lint"] {
			if e.Stands {
				got = append(got, e.Rules...)
			}
		}
		if len(by["lint"]) != 2 || !slices.Equal(got, c.want) {
			t.Errorf("%s: %d entries, the statement of %v stands, want of %v", name, len(by["lint"]), got, c.want)
		}
		if len(notes) != 2-len(c.want) {
			t.Errorf("%s: notes %q, want one for each statement the release leaves out", name, notes)
		}
	}
}
