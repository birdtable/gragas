package run_test

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// confirming is a change that keeps the name it was confirmed with and
// whether it was applied.
type confirming struct {
	change
	name    string
	applies int
}

func (c *confirming) Confirm(name string) { c.name = name }

func (c *confirming) Apply(ctx context.Context, d model.Digest) coreapi.Outcome {
	c.applies++
	return c.change.Apply(ctx, d)
}

// nothingLeft is a confirming change whose plan has nothing to do.
type nothingLeft struct{ confirming }

func (*nothingLeft) Preview(context.Context) (coreapi.Outcome, bool) {
	return coreapi.Outcome{Word: model.Done, Nothing: true}, false
}

func named(c run.Changer, mod func(*run.Plan)) run.Plan {
	return plan(c, func(p *run.Plan) {
		p.Name, p.What = "1.0.0", "release"
		mod(p)
	})
}

// TestAnApplyThatCannotBeTakenBackNeedsTheNameConfirmed: under --apply, a
// change that names what it removes is declined, unapplied, unless --confirm
// names it, and the ending says what --confirm gave; with the name it
// applies, handed the name. A plan with nothing to do ends done however it
// was confirmed. Planted failure: the Name check taken out of Run, or confirm
// not called.
func TestAnApplyThatCannotBeTakenBackNeedsTheNameConfirmed(t *testing.T) {
	t.Parallel()
	done := coreapi.Outcome{Word: model.Done, Changes: []string{"a.yaml"}, Run: "r1"}
	for name, c := range map[string]struct {
		confirmed string
		word      model.Word
		says      string
	}{
		"not given": {"", model.Declined, "--confirm did not name the release 1.0.0"},
		"wrong":     {"1.0.1", model.Declined, "--confirm named 1.0.1, not the release 1.0.0"},
		"given":     {"1.0.0", model.Done, ""},
	} {
		ch := &confirming{applied: done}
		h := &host{}
		run.Run(t.Context(), h, named(ch, func(p *run.Plan) { p.Applying, p.Confirmed = true, c.confirmed }))
		if h.ended == nil || h.ended.Word != c.word || !strings.Contains(h.ended.What, c.says) {
			t.Errorf("%s: ended %+v; want %q saying %q", name, h.ended, c.word, c.says)
		}
		if applied := c.word == model.Done; (ch.applies == 1) != applied || (ch.name == "1.0.0") != applied {
			t.Errorf("%s: applied %d times, confirmed %q", name, ch.applies, ch.name)
		}
	}
	h := &host{}
	run.Run(t.Context(), h, named(&nothingLeft{}, func(p *run.Plan) { p.Applying = true }))
	if h.ended == nil || h.ended.Word != model.Done {
		t.Errorf("a plan with nothing to do ended %+v; want done", h.ended)
	}
}

// TestAtATerminalTheNameIsTypedAfterTheYes: a yes then the name applies,
// handed the name; a yes then anything else, or the input ending, declines
// unapplied. Planted failure: typed skipped, or its answer not compared.
func TestAtATerminalTheNameIsTypedAfterTheYes(t *testing.T) {
	t.Parallel()
	done := coreapi.Outcome{Word: model.Done, Changes: []string{"a.yaml"}, Run: "r1"}
	for name, c := range map[string]struct {
		answers []string
		word    model.Word
	}{
		"the name":       {[]string{"y", " 1.0.0 "}, model.Done},
		"another":        {[]string{"y", "1.0"}, model.Declined},
		"the input ends": {[]string{"y"}, model.Declined},
	} {
		ch := &confirming{applied: done}
		h := &host{answers: c.answers}
		run.Run(t.Context(), h, named(ch, func(p *run.Plan) { p.Ask = true }))
		if h.ended == nil || h.ended.Word != c.word || len(h.asked) != 2 || !strings.Contains(h.asked[1], "Type the release") {
			t.Errorf("%s: ended %+v, asked %q", name, h.ended, h.asked)
		}
		if applied := c.word == model.Done; (ch.applies == 1) != applied || (ch.name == "1.0.0") != applied {
			t.Errorf("%s: applied %d times, confirmed %q", name, ch.applies, ch.name)
		}
	}
}

// TestAStepSaysItsOwnReasonToAskForTheName: a plan that gives a reason says it
// wherever it asks for the name, at a terminal and in the ending of an apply not
// confirmed, and not that the step cannot be taken back; one that gives none
// says that. Planted failure: Hard left out of the question or of the ending.
func TestAStepSaysItsOwnReasonToAskForTheName(t *testing.T) {
	t.Parallel()
	const forever = "his cannot be taken back"
	for name, c := range map[string]struct{ hard, want string }{
		"no reason": {"", forever},
		"a reason":  {"this moves the project to another rulebook", "his moves the project to another rulebook"},
	} {
		asked, notGiven, wrong := &host{answers: []string{"y", "1.0"}}, &host{}, &host{}
		run.Run(t.Context(), asked, named(&confirming{}, func(p *run.Plan) { p.Ask, p.Hard = true, c.hard }))
		run.Run(t.Context(), notGiven, named(&confirming{}, func(p *run.Plan) { p.Applying, p.Hard = true, c.hard }))
		run.Run(t.Context(), wrong, named(&confirming{}, func(p *run.Plan) { p.Applying, p.Hard, p.Confirmed = true, c.hard, "1.0" }))
		if len(asked.asked) != 2 || notGiven.ended == nil || wrong.ended == nil {
			t.Fatalf("%s: asked %q, ended %+v and %+v; want a yes and a name asked, and two endings", name, asked.asked, notGiven.ended, wrong.ended)
		}
		for place, got := range map[string]string{"question": asked.asked[1], "ending with no name": notGiven.ended.What, "ending with another": wrong.ended.What} {
			if !strings.HasPrefix(got, "T"+c.want) && !strings.HasPrefix(got, "t"+c.want) {
				t.Errorf("%s: the %s is %q; want it to open with the reason", name, place, got)
			}
			if c.hard != "" && strings.Contains(got, forever) {
				t.Errorf("the %s is %q; want no word that it cannot be taken back", place, got)
			}
		}
	}
}
