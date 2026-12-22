package link

import (
	"strings"
	"testing"
)

// TestEveryOfferedViewSaysWhatItHolds: each view a query is offered has its own
// sentence, and a view of proposed rules says what its view without the prefix
// says, of proposed rules, which no check holds.
// Risk: a view is listed with no word of what it holds, or one of proposed rules
// reads as one of rules in force.
func TestEveryOfferedViewSaysWhatItHolds(t *testing.T) {
	t.Parallel()
	said, holds := map[string]string{}, map[string]string{}
	for _, v := range Offered() {
		if strings.TrimSpace(v.Holds) == "" {
			t.Errorf("the view %s has no sentence", v.Name)
		}
		if other, ok := said[v.Holds]; ok {
			t.Errorf("the views %s and %s have one sentence", other, v.Name)
		}
		said[v.Holds], holds[v.Name] = v.Name, v.Holds
	}
	for name, got := range holds {
		inForce, proposed := strings.CutPrefix(name, "proposed_")
		if !proposed {
			continue
		}
		want := strings.Replace(holds[inForce], "rules in force", "proposed rules, which no check holds", 1)
		if got != want || want == holds[inForce] {
			t.Errorf("the view %s says %q, want %q", name, got, want)
		}
	}
}
