package plugintest_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model"
)

// noPlan is the full bundle of a plugin that provides no plan, with no plan
// case and a stand-in that answers none.
func noPlan(t *testing.T) plugintest.Bundle {
	t.Helper()
	b := full()
	b.Manifest = fullManifest("findings, plan, rank", "findings, rank")
	b.Cases = withoutCase(withoutCase(b.Cases, "5-plan"), "6-plan")
	p := standin()
	p.OnPlan = nil
	b.Plugin = answer(b.Cases, opened(t, p))
	return b
}

func word(t *testing.T, b plugintest.Bundle) (model.Word, []model.PluginCheck) {
	t.Helper()
	checks := plugintest.Run(t.Context(), withEngine(), b)
	return model.PluginTest{Checks: checks}.Word(), checks
}

// TestABundleThatProvidesNoPlanCanEndDone: C13 asks nothing of a plugin with no
// plan, so it does not keep the run from done, which a release takes alone.
// Risk: a plugin without plan that could never be released.
func TestABundleThatProvidesNoPlanCanEndDone(t *testing.T) {
	t.Parallel()
	got, checks := word(t, noPlan(t))
	if got != model.Done || checks[12].Status != model.CheckNotAsked {
		t.Errorf("the word is %s and C13 %s, want done and not asked: %+v", got, checks[12].Status, checks)
	}
}

// TestABundleThatProvidesPlanWithNoPlanRunIsNotReady: with plan in provides,
// C13 that did not run still keeps the run from done.
func TestABundleThatProvidesPlanWithNoPlanRunIsNotReady(t *testing.T) {
	t.Parallel()
	b := full()
	b.Cases = withoutCase(withoutCase(b.Cases, "5-plan"), "6-plan")
	b.Plugin = answer(b.Cases, opened(t, standin()))
	got, checks := word(t, b)
	if checks[12].Status != model.CheckNotRun || got == model.Done {
		t.Errorf("the word is %s and C13 %s, want not done and not run", got, checks[12].Status)
	}
}
