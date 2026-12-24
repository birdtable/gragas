package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestApprovalTakesTheCILineAndTheBaseline: each form is taken with the
// tool's name filled, and an upgrade says each that moved.
func TestApprovalTakesTheCILineAndTheBaseline(t *testing.T) {
	t.Parallel()
	hook, all, record := "{tool} run --staged", "{tool} run", "{tool} record"
	command := modelplugin.Tool{Tool: "alpha", Wiring: &modelplugin.Wiring{
		RunLine: &hook, RunLineAll: &all, Baseline: &modelplugin.WiringBaseline{Command: &record},
	}}
	if got, want := coreapi.ApprovalLines(command), []string{"alpha run --staged", "alpha run", "alpha record", "", ""}; !slices.Equal(got, want) {
		t.Errorf("a command: %q, want %q", got, want)
	}
	setting := modelplugin.Tool{Tool: "alpha", Wiring: &modelplugin.Wiring{
		Baseline: &modelplugin.WiringBaseline{Setting: &modelplugin.WiringBaselineSetting{At: "/issues/since", Value: "HEAD"}},
	}}
	if got, want := coreapi.ApprovalLines(setting), []string{"", "", "", "/issues/since", "HEAD"}; !slices.Equal(got, want) {
		t.Errorf("a setting: %q, want %q", got, want)
	}
	want := []string{
		"the hook line changed: none (was alpha run --staged)",
		"the CI line changed: none (was alpha run)",
		"the baseline changed: set /issues/since to HEAD (was alpha record)",
	}
	if got := coreapi.LinkLines(command, setting); !slices.Equal(got, want) {
		t.Errorf("the upgrade says %q, want %q", got, want)
	}
}
