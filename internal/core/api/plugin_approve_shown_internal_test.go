package coreapi

import (
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheApprovalShowsAQuotedGlobAsWritten: the person approving puts the line
// into a hook or a workflow, so the glob keeps its double quotes.
func TestTheApprovalShowsAQuotedGlobAsWritten(t *testing.T) {
	t.Parallel()
	line, all := `node_modules/.bin/{tool} "**/*.{css,scss}"`, `node_modules/.bin/{tool} "**/*.css"`
	m := modelplugin.Tool{Tool: "stylelint", Wiring: &modelplugin.Wiring{RunLine: &line, RunLineAll: &all}}
	if got, want := runShown(m), `node_modules/.bin/stylelint "**/*.{css,scss}"`; got != want {
		t.Errorf("hook line %q, want %q", got, want)
	}
	if got, want := runAllShown(m), `node_modules/.bin/stylelint "**/*.css"`; got != want {
		t.Errorf("CI line %q, want %q", got, want)
	}
}
