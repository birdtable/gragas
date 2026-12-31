package run_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// looked is a change that can be shown and never applied: an apply fails the
// test.
type looked struct {
	t      *testing.T
	out    coreapi.Outcome
	ready  bool
	to     string
	stands string
}

func (c *looked) Preview(context.Context) (coreapi.Outcome, bool) { return c.out, c.ready }
func (c *looked) MovesTo() string                                 { return c.to }
func (c *looked) Unchanged() string                               { return c.stands }
func (c *looked) Apply(context.Context, model.Digest) coreapi.Outcome {
	c.t.Error("a plan that is only shown was applied")
	return coreapi.Outcome{}
}

// TestAPlanThatIsOnlyShownIsNeverApplied: a shown plan ends done, asks nothing,
// marks nothing applied, heads its files with what would change, and names the
// line that applies it: upgrade's for a move and preset's for an edit. With no
// file it names neither line, nor the history's. A plan of nothing says what
// was compared and how to compare with an older commit.
//
// Risk: a person who only looked has changed the project, or is told that
// something was written. Planted: the yes asked for, the heading of an apply
// kept, and the line named for a move given to an edit.
func TestAPlanThatIsOnlyShownIsNeverApplied(t *testing.T) {
	t.Parallel()
	loosen := []model.Section{{Title: "Loosen (1)", Lines: []string{"a.b.1 (should, active): must, now should"}}}
	record := &model.Target{Path: ".gragas/history.jsonl", Append: true}
	filed := model.Plan{Sections: loosen, Files: []model.Target{{Path: "pin.json", Before: "x"}}, Record: record}
	for name, c := range map[string]struct {
		change     looked
		what, next string
		prose      bool
		drawn      []string
	}{
		"a move": {looked{out: coreapi.Outcome{Plan: filed}, ready: true, to: "1.2.0"}, "plan writes nothing", "gragas upgrade --to 1.2.0 --apply", false,
			[]string{"Loosen (1)", "  a.b.1 (should, active): must, now should", "Files that would change", "  replace pin.json", "  append to .gragas/history.jsonl"}},
		"an edit": {looked{out: coreapi.Outcome{Plan: filed}, ready: true}, "plan writes nothing", "gragas preset --apply", false,
			[]string{"Loosen (1)", "  a.b.1 (should, active): must, now should", "Files that would change", "  replace pin.json", "  append to .gragas/history.jsonl"}},
		"no file": {looked{out: coreapi.Outcome{Plan: model.Plan{Sections: loosen, Record: record}}, ready: true}, "plan writes nothing", "", false,
			[]string{"Loosen (1)", "  a.b.1 (should, active): must, now should", "Files that would change"}},
		"nothing": {looked{out: coreapi.Outcome{Word: model.Done, Nothing: true}, stands: "nothing would change. Compared: a, with b"}, "nothing would change. Compared: a, with b",
			"to compare with an older commit, type gragas check --list --since <ref>", true, nil},
	} {
		h, kept := &host{}, 0
		c.change.t = t
		if code := run.Look(t.Context(), h, plan(&c.change, nil), func(model.Plan) { kept++ }); code != 0 || h.ended == nil {
			t.Fatalf("%s: exit %d, ended %+v", name, code, h.ended)
		}
		if h.ended.Word != model.Done || h.ended.What != c.what || h.ended.Next != c.next || h.ended.Prose != c.prose {
			t.Errorf("%s: ends on %+v", name, h.ended)
		}
		if got := h.drawn(); !slices.Equal(got, c.drawn) {
			t.Errorf("%s: draws\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(c.drawn, "\n"))
		}
		if kept != 1 || h.applied || len(h.asked) > 0 || len(h.changes) > 0 {
			t.Errorf("%s: kept %d, applied %v, asked %q, changes %q", name, kept, h.applied, h.asked, h.changes)
		}
	}
}

// TestAPlanThatCannotBeMadeEndsAsItsChangeWould: a refusal keeps its word, and
// nothing is kept for the document. Risk: a plan that could not be made reads as
// one of no change. Planted: every end taken as done.
func TestAPlanThatCannotBeMadeEndsAsItsChangeWould(t *testing.T) {
	t.Parallel()
	h := &host{}
	c := &looked{t: t, out: coreapi.Outcome{Word: model.Failed}, stands: "nothing would change"}
	run.Look(t.Context(), h, plan(c, nil), func(model.Plan) { t.Error("a plan that was not made is kept") })
	if h.ended == nil || h.ended.Word != model.Failed || strings.Contains(h.ended.What, "nothing would change") {
		t.Errorf("ends on %+v", h.ended)
	}
}

// TestTheMoveOfANamedRulebookIsSaidWithItsName: the line that applies a plan
// asked of one rulebook by name holds the name, behind the plan's mask.
//
// Risk: a listed name is printed in the line to type.
func TestTheMoveOfANamedRulebookIsSaidWithItsName(t *testing.T) {
	t.Parallel()
	h := &host{}
	c := &looked{t: t, out: coreapi.Outcome{Plan: model.Plan{Files: []model.Target{{Path: "pin.json"}}}}, ready: true, to: "1.2.0"}
	p := plan(c, nil)
	p.Rulebook, p.Mask = "listed", func(s string) string { return strings.ReplaceAll(s, "listed", "***") }
	run.Look(t.Context(), h, p, func(model.Plan) {})
	const want = "gragas upgrade --rulebook *** --to 1.2.0 --apply"
	if h.ended == nil || h.ended.Next != want {
		t.Errorf("ends on %+v, want %s", h.ended, want)
	}
}
