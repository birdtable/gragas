package root

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// ends is a change whose apply ends as it is.
type ends coreapi.Outcome

func (e ends) Preview(context.Context) (coreapi.Outcome, bool) { return coreapi.Outcome(e), true }

func (e ends) Apply(context.Context, model.Digest) coreapi.Outcome { return coreapi.Outcome(e) }

// endHost keeps what a run ends on, and is asked for no more than that.
type endHost struct {
	run.Host
	ended run.Ending
}

func (*endHost) Fault(error) {}

func (*endHost) MarkApplied() {}

func (h *endHost) End(e run.Ending, _ ...model.Block) int {
	h.ended = e
	return 0
}

// steppedFix is a release refused with a fix of two lines to type.
type steppedFix struct{ error }

func (e steppedFix) Unwrap() error { return e.error }

func (steppedFix) Steps() []string { return []string{"mkdir zorbquux", "gragas release"} }

// TestAnEndingSaysWhetherItsHintIsAdvice: a run's ending says its hint is advice
// where the refusal it ends on says so, and where the stop over a release
// refused does. Left out it is a line to type, and so are the steps of a fix,
// whatever the hint beside them is.
//
// Risk: a step shown with <name> in it, as a line to type.
func TestAnEndingSaysWhetherItsHintIsAdvice(t *testing.T) {
	t.Parallel()
	refused, err := model.NewRefusal(model.Refused, "no", nil, "ask zorbquux")
	if err != nil {
		t.Fatal(err)
	}
	advised := refused.AsAdvice()
	j := changedPreset(t, 0)
	_, _, err = coreapi.ProjectPresetCheck(t.Context(), j.p.World, string(j.root), pinPath,
		coreapi.ProjectAsk{Files: projectFiles(), Releases: coreapi.Releases{Cache: config.ReleasesDir(j.p.Config.CacheDir), Contracts: j.p.Contract}})
	stop, ok := errors.AsType[*model.PresetStop](err)
	if !ok || !stop.Advice {
		t.Fatalf("control: preset over a release that changed ends on %v, no stop with advice", err)
	}
	over := func(advice bool, cause error) coreapi.Outcome {
		return coreapi.Outcome{Word: model.Failed, RolledBack: true,
			Cause: &model.PresetStop{Word: model.Refused, Why: "no", Next: "ask zorbquux", Advice: advice, Cause: cause}}
	}
	for name, c := range map[string]struct {
		out   coreapi.Outcome
		prose bool
		steps []string
	}{
		"a refusal's advice":        {coreapi.Outcome{Word: model.Refused, Refusal: &advised}, true, advised.Steps()},
		"a refusal's line":          {coreapi.Outcome{Word: model.Refused, Refusal: &refused}, false, refused.Steps()},
		"advice over a release":     {over(true, stop.Cause), true, nil},
		"a line over a release":     {over(false, stop.Cause), false, nil},
		"steps, and advice by them": {over(true, steppedFix{stop.Cause}), false, steppedFix{}.Steps()},
	} {
		h := &endHost{}
		run.Run(t.Context(), h, run.Plan{Path: "gragas test", Takes: true, Applying: true, Change: ends(c.out)})
		if h.ended.Word != model.Refused || h.ended.Prose != c.prose || !slices.Equal(h.ended.Steps, c.steps) {
			t.Errorf("%s: ends %+v, want refused, prose %v and the steps %q", name, h.ended, c.prose, c.steps)
		}
	}
}
