package coreapi

import (
	"slices"
	"strings"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnUpgradeKeepsTheWaiverOnEveryNpmLine: the line that changed carries the
// waiver of a line that did not, which npm asks of every later install.
// Planted failure: the changed line is printed without it, and npm refuses it.
func TestAnUpgradeKeepsTheWaiverOnEveryNpmLine(t *testing.T) {
	t.Parallel()
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	install := func(words ...string) modelplugin.Tool {
		return modelplugin.Tool{Wiring: &modelplugin.Wiring{Install: words}}
	}
	waives := install("npm", "install", "--legacy-peer-deps", "w@1.0.0")
	side := func(version string) installSide {
		released := map[string]modelplugin.Tool{"alpha": install("npm", "install", "a@"+version), "waiving": waives}
		return installSide{ask: ProjectWiringAsk{Line: line, Released: released}, tools: []string{"alpha", "waiving"}}
	}
	got, err := installMoves(side("1.0.0"), side("1.1.0"), packageManager{})
	want := []string{"npm install --legacy-peer-deps a@1.1.0", "changed: a 1.0.0 to 1.1.0"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}
