package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseOnAPrivateBaseSaysItIsPrivate: the release of a rulebook on a
// private one is refused where the rulebook does not say private itself, and
// made where it does, or where the base is public.
// Risk: a private base's texts are released under a rulebook that a project
// not marked private gets whole.
func TestAReleaseOnAPrivateBaseSaysItIsPrivate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		privateBase, private, refused bool
	}{{true, false, true}, {true, true, false}, {false, false, false}} {
		pw, releases := overABaseMarked(t, tc.privateBase, tc.private)
		pw.steps.bads = []string{"", atBaseFinding}
		ask := proveAsk(pw.root, true)
		ask.Releases = releases
		if got, err := coreapi.Prove(t.Context(), pw.ports, ask); err != nil || got.Word != model.Done {
			t.Fatalf("%+v: prove: %+v, %v", tc, got, err)
		}
		pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{{Name: "lint-a", Version: "1.0.0"}: {Locked: proveBundle, Read: proveBundle}})
		plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
		if tc.refused {
			if err == nil || !strings.Contains(err.Error(), "the base is a private rulebook") {
				t.Errorf("%+v: PlanRelease = %v, want the refusal", tc, err)
			}
			continue
		}
		if err != nil || len(plan.Refused) > 0 {
			t.Errorf("%+v: PlanRelease = %+v, %v, want a plan", tc, plan.Refused, err)
		}
	}
}
