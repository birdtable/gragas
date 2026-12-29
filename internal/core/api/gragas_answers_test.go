package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
)

// TestABindingGragasAnswersAsksForNoPlugin: a rule bound to a key gragas
// computes, at rung 0, or to a recorded run stops neither preset nor the tools
// listing for want of a plugin. A key gragas does not know, or a computed one
// at rung 1, still does, also beside every known one.
//
// Risk: preset refuses a rulebook that binds gragas's own checks, or passes a
// typing error that no check will ever read.
func TestABindingGragasAnswersAsksForNoPlugin(t *testing.T) {
	t.Parallel()
	bound := func(rung int, keys ...string) []model.Rule {
		r := presetRulesActive()
		for _, k := range keys {
			r[0].Bindings = append(r[0].Bindings, model.Binding{Tool: audit.Program, Target: model.TargetConfig, Key: k, Severity: model.SeverityError, Rung: model.Rung(rung), RunPoint: model.RunPush})
		}
		return r
	}
	const unknown, recorded = "lnik", "record-store-mutation-1"
	recordedRun := func() []model.Rule {
		r := bound(0, recorded)
		r[0].Bindings[len(r[0].Bindings)-1].Value = "compare-write"
		return r
	}
	for name, c := range map[string]struct {
		rules []model.Rule
		asks  bool
	}{
		"a computed key":                  {bound(0, audit.KeyLink), false},
		"every computed key":              {bound(0, audit.ComputedKeys()...), false},
		"a computed key at rung 1":        {bound(1, audit.KeyLink), true},
		"a recorded run":                  {recordedRun(), false},
		"an unknown key":                  {bound(0, unknown), true},
		"an unknown key beside the known": {bound(0, append(audit.ComputedKeys(), unknown)...), true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := presetBook(t, c.rules, nil)
			l, err := coreapi.ListTools(t.Context(), w.Ports(), root)
			if err != nil {
				t.Fatal(err)
			}
			if got := slices.Contains(coreapi.Unserved(l), audit.Program); got != c.asks {
				t.Errorf("tools: unserved %v, want gragas among them %t", coreapi.Unserved(l), c.asks)
			}
			change, ref, err := coreapi.Preset(t.Context(), w.Ports(), changeAsk(root, "gragas preset"))
			said := fmt.Sprint(ref, err)
			if c.asks && (change != nil || !strings.Contains(said, audit.Program)) {
				t.Errorf("preset is not refused over gragas: %s", said)
			}
			if !c.asks && (change == nil || ref != nil || err != nil) {
				t.Errorf("preset is refused: %s", said)
			}
		})
	}
}
