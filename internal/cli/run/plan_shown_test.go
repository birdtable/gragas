package run_test

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// shownChange previews a plan of one section that writes nothing.
type shownChange struct{ change }

func (*shownChange) Preview(context.Context) (coreapi.Outcome, bool) {
	return coreapi.Outcome{Plan: model.Plan{
		Delta:    model.Delta{Changes: []model.Change{{Entity: "lock", Field: "release", Before: "1.2.0", After: "1.3.0"}}},
		Sections: []model.Section{{Title: "What changes", Lines: []string{"the lock moves"}}},
	}}, true
}

func shownPlan(c run.Changer) run.Plan {
	return run.Plan{Path: "gragas test", Change: c, Next: "gragas status", Ask: true, Shown: true}
}

// TestAShownPlanPrintsAndDeclinesWithNothingAskedOnItsOwnLine: a command
// that takes no --apply and is shown prints its plan, asks nothing even at
// a terminal, and ends declined on the line it names, with no footer, since
// there is no flag to give. Risk: a person asked "apply?" of a plan nothing
// applies, or told to type a flag the command refuses.
func TestAShownPlanPrintsAndDeclinesWithNothingAskedOnItsOwnLine(t *testing.T) {
	t.Parallel()
	h := &host{answers: []string{"yes"}}
	run.Run(t.Context(), h, shownPlan(&shownChange{}))
	if h.died != "" || h.ended == nil || h.ended.Word != model.Declined || h.ended.Next != "gragas status" || len(h.asked) != 0 || h.applied {
		t.Fatalf("died %q, ended %+v, asked %v, applied %v", h.died, h.ended, h.asked, h.applied)
	}
	if len(h.lead) == 0 || h.lead[0] != (model.Heading{Text: "What changes"}) {
		t.Errorf("lead = %+v, want the plan's sections", h.lead)
	}
	for _, b := range h.lead {
		if _, ok := b.(model.DryRunFooter); ok {
			t.Errorf("lead = %+v, want no footer naming a flag", h.lead)
		}
	}
}

// TestAShownPlanThatNamesAFileToWriteIsAWiringFault: what is written where
// would claim a write that is never made, and a shown plan with no line to
// end on could not end declined. A plan with nothing to do ends as the form
// ends it. Risk: a shown plan that lists writes it never makes.
func TestAShownPlanThatNamesAFileToWriteIsAWiringFault(t *testing.T) {
	t.Parallel()
	h := &host{}
	if code := run.Run(t.Context(), h, shownPlan(&change{})); code != 1 || h.died == "" || h.ended != nil {
		t.Fatalf("code %d, died %q, ended %+v; want a wiring fault", code, h.died, h.ended)
	}
	noLine := &host{}
	p := shownPlan(&shownChange{})
	p.Next = ""
	if code := run.Run(t.Context(), noLine, p); code != 1 || noLine.died == "" || noLine.ended != nil {
		t.Fatalf("no line: code %d, died %q, ended %+v; want a wiring fault", code, noLine.died, noLine.ended)
	}
	done := &host{}
	run.Run(t.Context(), done, shownPlan(&nothingLeft{}))
	if done.ended == nil || done.ended.Word != model.Done {
		t.Fatalf("ended %+v, want done", done.ended)
	}
}
