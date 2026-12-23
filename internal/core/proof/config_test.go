package proof_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestABindingNeedsAConfigForAValueOptionsOrOff: each of the three is said by
// a config file alone, so a plugin with no preset cannot run it.
func TestABindingNeedsAConfigForAValueOptionsOrOff(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		b    model.Binding
		want bool
	}{
		"bare":    {model.Binding{Severity: model.SeverityError}, false},
		"a value": {model.Binding{Value: true}, true},
		"options": {model.Binding{Options: map[string]any{"max": 3}}, true},
		"off":     {model.Binding{Severity: model.SeverityOff}, true},
	} {
		if got := proof.NeedsConfig(tc.b); got != tc.want {
			t.Errorf("%s: NeedsConfig = %v, want %v", name, got, tc.want)
		}
	}
}
