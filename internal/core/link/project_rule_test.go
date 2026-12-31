package link

import "testing"

// TestARuleOfALaterRulebookIsARuleID: what names a rule in a project of several
// rulebooks reads as one. Risk: explain takes <book>:<id> for a path.
func TestARuleOfALaterRulebookIsARuleID(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		"go.errors.1": true, "second:go.errors.1": true, "shared go:go.errors.1": true,
		":go.errors.1": false, "second:": false, "second:go": false,
	} {
		if got := IsRuleID(s); got != want {
			t.Errorf("%q: %v", s, got)
		}
	}
}
