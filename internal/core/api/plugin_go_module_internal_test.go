package coreapi

import (
	"slices"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnUpgradeSaysThatGoModuleChanged: the plan of an upgrade says, in the
// approval's words, that a plugin newly says, or no longer says, that its tool
// needs a Go module.
// Risk: a hook line appears or goes with an upgrade, and the person is not told why.
func TestAnUpgradeSaysThatGoModuleChanged(t *testing.T) {
	t.Parallel()
	yes := true
	silent := modelplugin.Tool{Tool: "lint", Wiring: &modelplugin.Wiring{}}
	says := modelplugin.Tool{Tool: "lint", Wiring: &modelplugin.Wiring{GoModule: &yes}}
	same := func(s string) string { return s }
	for name, c := range map[string]struct {
		old, now modelplugin.Tool
		want     []string
	}{
		"newly said":     {silent, says, []string{"go module changed: needed, as the plugin says (was none)"}},
		"no longer said": {says, silent, []string{"go module changed: none (was needed, as the plugin says)"}},
		"said by both":   {says, says, nil},
		"said by none":   {silent, silent, nil},
	} {
		if got := linkLines(c.old, c.now, same); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := goModuleShown(says); got != "needed, as the plugin says" {
		t.Errorf("the approval says %q", got)
	}
}
