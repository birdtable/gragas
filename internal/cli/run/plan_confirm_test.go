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
		ch := &confirming{change: change{applied: done}}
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
		ch := &confirming{change: change{applied: done}}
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
