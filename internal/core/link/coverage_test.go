package link_test

import (
	"cmp"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

func covBind(tool, key string, rung model.Rung) model.Binding {
	return model.Binding{Tool: tool, Target: model.TargetConfig, Key: key, Rung: rung}
}

func covRule(id string, bs ...model.Binding) model.Rule {
	return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: model.Must, Bindings: bs, Pairs: []model.Pair{{Number: 1}}}
}

// covered is the coverage of the rules, each standing as stands says of it and
// planned when it says nothing: the rows a test writes in the view's place.
func covered(rules []model.Rule, stands map[model.RuleID]model.Standing, up map[string]model.Upstream) model.Coverage {
	held := make([]model.Held, len(rules))
	for i, r := range rules {
		held[i] = model.Held{Rule: r.ID, Standing: cmp.Or(stands[r.ID], model.StandingPlanned)}
	}
	return link.Coverage(model.Book{Rules: rules}, held, up)
}

// TestAnUnboundRulebookHoldsNothingAndExplainsNothing: no binding is zero rules
// held, zero entries explained, and every rule is listed as planned.
func TestAnUnboundRulebookHoldsNothingAndExplainsNothing(t *testing.T) {
	t.Parallel()
	c := covered([]model.Rule{covRule("go.errors.1"), covRule("go.errors.2")}, nil, nil)
	if c.RulesHeld() != 0 || len(c.Entries) != 0 || len(c.Unmapped) != 0 || len(c.Rules) != 2 || false {
		t.Fatalf("got %+v", c)
	}
	for _, r := range c.Rules {
		if r.Standing != model.StandingPlanned || r.Held {
			t.Fatalf("%s is %s held=%v", r.Rule, r.Standing, r.Held)
		}
	}
}

// TestABoundRuleIsHeldOnlyOnceProvenAndItsEntryIsExplained: a binding that has
// not run explains its entry and holds nothing.
func TestABoundRuleIsHeldOnlyOnceProvenAndItsEntryIsExplained(t *testing.T) {
	t.Parallel()
	r := covRule("go.errors.1", covBind("lint", "errcheck", 1))
	for standing, held := range map[model.Standing]int{model.StandingPlanned: 0, model.StandingEnforced: 1, model.StandingReviewed: 1} {
		c := covered([]model.Rule{r}, map[model.RuleID]model.Standing{r.ID: standing}, nil)
		if c.RulesHeld() != held || len(c.Entries) != 1 || c.Entries[0].Entry != "config: errcheck" || !slices.Equal(c.Entries[0].Rules, []model.RuleID{"go.errors.1"}) {
			t.Fatalf("%s: got %+v", standing, c)
		}
	}
}

func upstream() map[string]model.Upstream {
	return map[string]model.Upstream{"lint": {Tool: "lint",
		Sets:     []model.UpstreamSet{{Preset: "recommended", Entries: []string{"a", "b", "c"}}},
		Observed: []string{"a", "b", "c", "d"}}}
}

// TestAnAdoptedSetIsOneCoveredUnitAndAnEntryAddedAfterThePinIsUnmapped is the
// plant's test: a set adopted whole at rung 0 counts as one entry, naming its
// members, and the entry the upstream holds now that the set did not at the pin
// is the one unmapped. A count by entry (three explained, none unmapped) turns
// it red.
func TestAnAdoptedSetIsOneCoveredUnitAndAnEntryAddedAfterThePinIsUnmapped(t *testing.T) {
	t.Parallel()
	r := covRule("go.style.1", covBind("lint", "recommended", 0))
	c := covered([]model.Rule{r}, map[model.RuleID]model.Standing{r.ID: model.StandingEnforced}, upstream())
	if len(c.Entries) != 1 || c.Entries[0].Set != "recommended" || !slices.Equal(c.Entries[0].Members, []string{"a", "b", "c"}) {
		t.Fatalf("the set is not one unit: %+v", c.Entries)
	}
	if want := []model.CoverUnmapped{{Tool: "lint", Entry: "d"}}; !slices.Equal(c.Unmapped, want) {
		t.Fatalf("unmapped %+v, want %+v", c.Unmapped, want)
	}
	if c.RulesHeld() != 1 {
		t.Fatalf("held %d", c.RulesHeld())
	}
}

// TestASetNoBindingAdoptsExplainsNothingAndAToolWithNoFileCountsZero: the
// same set at rung 1 is no adoption, so its entries are unmapped; a tool with
// no upstream file has no unmapped entry.
func TestASetNoBindingAdoptsExplainsNothingAndAToolWithNoFileCountsZero(t *testing.T) {
	t.Parallel()
	r := covRule("go.style.1", covBind("lint", "recommended", 1), covBind("other", "x", 1))
	c := covered([]model.Rule{r}, nil, upstream())
	if len(c.Unmapped) != 4 || c.Entries[0].Set != "" {
		t.Fatalf("got %+v", c)
	}
	if c = covered([]model.Rule{r}, nil, nil); len(c.Unmapped) != 0 {
		t.Fatalf("no file counts zero: %+v", c.Unmapped)
	}
}
