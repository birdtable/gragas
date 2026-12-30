package coreapi

import (
	"slices"
	"strings"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnApprovalAndAnUpgradeSayTheLineForTheSecondFile: an approval shows
// wiring.run_line_shown with the tool filled and {shown} as written, and the
// plan of an upgrade says when the line changes.
// Risk: a person is later shown a command they never read.
func TestAnApprovalAndAnUpgradeSayTheLineForTheSecondFile(t *testing.T) {
	t.Parallel()
	none := modelplugin.Tool{Tool: "lint", Wiring: &modelplugin.Wiring{}}
	has := modelplugin.Tool{Tool: "lint", Wiring: &modelplugin.Wiring{RunLineShown: new("{tool} --config {shown}")}}
	const line = "lint --config {shown}"
	if got := shownLineShown(has); got != line {
		t.Errorf("the approval says %q, want %q", got, line)
	}
	same := func(s string) string { return s }
	for name, c := range map[string]struct {
		old, now modelplugin.Tool
		want     []string
	}{
		"newly given":   {none, has, []string{"the line with the second file changed: " + line + " (was none)"}},
		"no longer":     {has, none, []string{"the line with the second file changed: none (was " + line + ")"}},
		"given by both": {has, has, nil},
		"given by none": {none, none, nil},
	} {
		if got := linkLines(c.old, c.now, same); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	said := saidTool(has, func(s string) string {
		if strings.Contains(s, "--config") {
			return strings.ReplaceAll(s, "--config", "--said")
		}
		return s
	})
	if got := shownLineShown(said); got != "lint --said {shown}" {
		t.Errorf("the masked line is %q", got)
	}
}
