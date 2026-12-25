package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestCheckSaysTheHookLineOfAToolInForceInOnePackage: the pin declares both
// kinds, so its own scope is exempt from the one rule of standin, and the one
// package of the other kind brings the rule into force: check names the hook
// line of standin. Planted failure: check reads the declared scope alone.
func TestCheckSaysTheHookLineOfAToolInForceInOnePackage(t *testing.T) {
	t.Parallel()
	bound := func(book string) string {
		const kinds, rules = `"format": 0, "layers"`, `"rules": [`
		if !strings.Contains(book, kinds) || !strings.Contains(book, rules) {
			t.Fatal("the stand-in bundle has another shape now: plant this again")
		}
		book = strings.Replace(book, kinds, `"format": 0, "kinds": [{"slug": "library", "name": "Library"}, {"slug": "tool", "name": "Tool"}], "layers"`, 1)
		return strings.Replace(book, rules, rules+`{"id": "go.errors.9", "statement": "Hold it.", "strength": "must", "status": "active",
			"reasoning": {}, "origin": "authored", "scope": {"parts": ["go"]},
			"exemptions": [{"kinds": ["library"], "reason": "It has no main package."}],
			"bindings": [{"tool": "standin", "target": "source", "key": "a", "value": true, "severity": "error", "rung": 1, "run_point": "commit"}]},`, 1)
	}
	got, _, err := placedProject{
		bundle:   bound,
		tags:     `,"kind:library","kind:tool"`,
		manifest: []string{`"warning": false, `, `"warning": false, "wiring": {"run_line": "{tool} ./..."}, `},
		files: map[string]string{
			"lib/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nkinds: [library]\n"),
			"cmd/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\nkinds: [tool]\n"),
		},
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			// the work tree is walked: the world's index holds no file
			a.OpenHistory = func() (port.History, error) { return nil, errors.New("no history") }
			a.Files.Manifest, a.Tiers = ".gragas/manifest.json", coreapi.LoadTiers(embedded(t).Ports().Assets)
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	// .git is a file here, so a hook's line is named in a row and not looked for
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "of standin") }) {
		t.Errorf("rows = %+v, want the hook line of standin looked for", got.NotChecked)
	}
}
