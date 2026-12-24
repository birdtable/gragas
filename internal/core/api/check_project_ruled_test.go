package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleIsNamedByWhatAFindingSaysOfItsFile: an agent file edited or gone is
// under the rule bound to installed, a placed file out of date under the one
// bound to placed, a stale rendering and another kind under none.
//
// Planted: a kind taken out of ruleByDigest, or the stale rendering put in.
func TestARuleIsNamedByWhatAFindingSaysOfItsFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		kind model.GateKind
		file string
		want model.RuleID
	}{
		"an agent file edited":      {kind: model.GateRenderingEdited, file: "AGENTS.md", want: "a.b.1"},
		"an agent file gone":        {kind: model.GateRenderingMissing, file: "AGENTS.md", want: "a.b.1"},
		"a placed file differs":     {kind: model.GateInstalledFileDiffers, file: "sub/.gragas/presets/lint-a/a.json", want: "a.b.2"},
		"a placed file out of date": {kind: model.GatePlacedOutOfDate, file: ".gragas/presets/lint-a/a.json", want: "a.b.2"},
		"a stale rendering":         {kind: model.GateRenderingStale, file: "AGENTS.md"},
		"another finding":           {kind: model.GateToolConfig, file: "a.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found := []model.GateFinding{{Kind: c.kind, File: c.file}}
			coreapi.RuleByDigest(found, map[string]string{"installed": "a.b.1", "placed": "a.b.2"})
			if found[0].Rule != c.want {
				t.Errorf("rule = %q, want %q", found[0].Rule, c.want)
			}
		})
	}
}
