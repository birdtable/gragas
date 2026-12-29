package format

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func TestEveryAliasResolvesToExactlyOneRule(t *testing.T) {
	t.Parallel()
	var rules []model.Rule
	for i := range 200 {
		r := model.Rule{ID: model.RuleID(fmt.Sprintf("go.errors.%d", i+1))}
		for j := range i % 4 {
			r.Aliases = append(r.Aliases, model.RuleID(fmt.Sprintf("go.old%d.%d", j, i+1)))
		}
		rules = append(rules, r)
	}
	tab := NewTable(rules)
	checked := 0
	for _, r := range rules {
		for _, id := range append([]model.RuleID{r.ID}, r.Aliases...) {
			got, ok := tab.Resolve(id)
			if !ok || got.ID != r.ID {
				t.Fatalf("%s resolved to %v, %v; want %s", id, got.ID, ok, r.ID)
			}
			checked++
		}
	}
	if _, ok := tab.Resolve("go.errors.999"); ok || checked != 200+300 {
		t.Errorf("checked %d names; an unknown id resolved: %v", checked, ok)
	}
}

// BenchmarkResolveTenThousandRules records one build of the table and a
// lookup of every name; a scan per lookup would be quadratic and show here.
func BenchmarkResolveTenThousandRules(b *testing.B) {
	rules := make([]model.Rule, 10000)
	for i := range rules {
		rules[i] = model.Rule{ID: model.RuleID(fmt.Sprintf("go.errors.%d", i+1)), Aliases: []model.RuleID{model.RuleID(fmt.Sprintf("go.old.%d", i+1))}}
	}
	b.ResetTimer()
	for range b.N {
		t := NewTable(rules)
		for _, r := range rules {
			if _, ok := t.Resolve(r.Aliases[0]); !ok {
				b.Fatal("alias did not resolve")
			}
		}
	}
}
