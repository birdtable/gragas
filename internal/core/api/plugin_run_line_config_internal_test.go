package coreapi

import (
	"slices"
	"strings"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnApprovalAndAnUpgradeSayThePackageLine: an approval shows
// wiring.run_line_config with the tool filled and {config} as written, and the
// plan of an upgrade says when the line changes.
// Risk: a person is later shown a command they never read.
func TestAnApprovalAndAnUpgradeSayThePackageLine(t *testing.T) {
	t.Parallel()
	none := modelplugin.Tool{Tool: "lint", Wiring: &modelplugin.Wiring{}}
	has := modelplugin.Tool{Tool: "lint", Wiring: &modelplugin.Wiring{RunLineConfig: new("{tool} -p {config}")}}
	const line = "lint -p {config}"
	if got := configLineShown(has); got != line {
		t.Errorf("the approval says %q, want %q", got, line)
	}
	same := func(s string) string { return s }
	for name, c := range map[string]struct {
		old, now modelplugin.Tool
		want     []string
	}{
		"newly given":   {none, has, []string{"the package line changed: " + line + " (was none)"}},
		"no longer":     {has, none, []string{"the package line changed: none (was " + line + ")"}},
		"given by both": {has, has, nil},
		"given by none": {none, none, nil},
	} {
		if got := linkLines(c.old, c.now, same); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	said := saidTool(has, func(s string) string {
		if strings.Contains(s, " -p ") {
			return strings.ReplaceAll(s, " -p ", " -said ")
		}
		return s
	})
	if got := configLineShown(said); got != "lint -said {config}" {
		t.Errorf("the masked line is %q", got)
	}
}
