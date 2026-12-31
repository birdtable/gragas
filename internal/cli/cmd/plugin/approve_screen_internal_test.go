package plugin

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheApprovalScreenHoldsAQuotedGlobAsWritten builds the screen alone: it
// approves nothing.
func TestTheApprovalScreenHoldsAQuotedGlobAsWritten(t *testing.T) {
	t.Parallel()
	blocks := approvalScreen(model.PluginApproval{RunLine: `stylelint "**/*.css"`, RunLineAll: `stylelint "**/*.scss"`})
	var items []string
	for _, b := range blocks {
		if list, ok := b.(model.List); ok {
			items = append(items, list.Items...)
		}
	}
	for _, want := range []string{
		`hook line    stylelint "**/*.css" (printed, never run)`,
		`CI line      stylelint "**/*.scss" (printed, never run)`,
	} {
		if !slices.Contains(items, want) {
			t.Errorf("the screen does not hold %q: %q", want, items)
		}
	}
}
