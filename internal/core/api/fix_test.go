package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fixWorld is clashWorld with a source to cite: go.errors.1 is taken twice,
// and no rule cites a source or names an owner.
func fixWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("repo", map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure, "book/sources.yaml": projSources,
		"book/language/go/rules/errors.yaml": clashRules, "book/language/go/guide.md": ruleGuide,
	})
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

func fixReq(why *model.NewDecision, picks ...model.FixPick) model.FixRequest {
	return model.FixRequest{Picks: picks, Why: model.Why{New: why}}
}

// clashWhy is the new decision the renumber of the clash stands on.
func clashWhy() *model.NewDecision {
	return &model.NewDecision{Title: "Two branches took one id", Text: "Give the later rule a number of its own."}
}

// TestFixMenuOffersFromStructureAndListsTheRestWithTheirHandCommand: the clash
// is offered its renumber alone, go.errors.2 its cite and its owner, and what
// fix cannot mend, or what waits on the renumber, is listed with the command
// that mends it by hand. Risk: an offer the plan would refuse, or a finding
// dropped from the screen because it has no fix.
func TestFixMenuOffersFromStructureAndListsTheRestWithTheirHandCommand(t *testing.T) {
	t.Parallel()
	w, root := fixWorld(t)
	menu, err := coreapi.FixMenu(context.Background(), w.Ports(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	var offers []string
	for _, o := range menu.Offers {
		offers = append(offers, o.Pick(o.Takes))
	}
	// the attention order: by kind, then by rule; go.layout.1 is the guide's
	want := []string{"go.errors.1:renumber", "go.errors.2:cite=<source slug>", "go.layout.1:cite=<source slug>",
		"go.errors.2:owner=<name>", "go.layout.1:owner=<name>"}
	if !slices.Equal(offers, want) {
		t.Errorf("offers = %q, want %q", offers, want)
	}
	if o := menu.Offers[1]; !slices.Equal(o.Values, []string{"effective-go"}) {
		t.Errorf("the cite offers %q, not the book's sources", o.Values)
	}
	var waits, pair bool
	for _, u := range menu.Unoffered {
		if strings.Contains(u.What, "is also at") {
			t.Errorf("the clash the renumber mends is listed as having no fix: %+v", u)
		}
		waits = waits || strings.HasPrefix(u.What, "go.errors.1: it cites no source") && strings.Contains(u.What, "renumber first")
		pair = pair || strings.HasPrefix(u.What, "go.errors.2: it has no example pair") && strings.HasPrefix(u.Fix, "add good.* and bad.*")
	}
	if !waits || !pair {
		t.Errorf("unoffered (waits on the renumber %v, pair by hand %v):\n%+v", waits, pair, menu.Unoffered)
	}
}

// TestFixFoldsTheCorrectionsIntoOnePlanWithAHistoryLineForEach: a renumber and
// a cite, picked together, are one plan with one yes, and applying it writes
// both and two history lines. Risk: two plans applied one after the other, the
// second over a book the first has moved, or one line for two changes.
func TestFixFoldsTheCorrectionsIntoOnePlanWithAHistoryLineForEach(t *testing.T) {
	t.Parallel()
	w, root := fixWorld(t)
	req := fixReq(clashWhy(),
		model.FixPick{Rule: "go.errors.1", Correction: model.CorrectRenumber},
		model.FixPick{Rule: "go.errors.2", Correction: model.CorrectCite, Value: "effective-go"})
	c, ref, err := coreapi.Fix(context.Background(), w.Ports(), changeAsk(root, "gragas fix"), req)
	if err != nil || ref != nil {
		t.Fatalf("ref = %v, err = %v", ref, err)
	}
	if out := c.Apply(context.Background(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	got := read(t, w, root, "book/language/go/rules/errors.yaml")
	if !strings.Contains(got, "  - id: go.errors.3\n    statement: Return an error.\n") || !strings.Contains(got, "effective-go") {
		t.Errorf("the rules do not hold both corrections:\n%s", got)
	}
	hist := read(t, w, root, "book/history.jsonl")
	if strings.Count(hist, "\n") != 2 || !strings.Contains(hist, `"kind":"renumber"`) || !strings.Contains(hist, `"kind":"edit"`) {
		t.Errorf("history is not one line for each correction:\n%s", hist)
	}
}

// TestFixRefusesBeforeAnyPlan: each request below is refused on usage, in
// fix's words, and nothing is written. Risk: two picks on one field of one
// rule both planned, the second one's before value already stale, or a pick
// fix never offered planned anyway by the command behind it.
func TestFixRefusesBeforeAnyPlan(t *testing.T) {
	t.Parallel()
	cite := func(id, slug string) model.FixPick {
		return model.FixPick{Rule: model.RuleID(id), Correction: model.CorrectCite, Value: slug}
	}
	for _, tc := range []struct {
		name string
		req  model.FixRequest
		says string
	}{
		{"one field twice", fixReq(nil, cite("go.errors.2", "effective-go"), cite("go.errors.2", "other")),
			"go.errors.2:cite=effective-go and go.errors.2:cite=other both set the sources of go.errors.2"},
		{"not offered", fixReq(nil, model.FixPick{Rule: "go.errors.2", Correction: model.CorrectConfirm}),
			"confirm is not offered for go.errors.2: it is offered cite, owner"},
		{"a clashed id is offered its renumber alone", fixReq(nil, cite("go.errors.1", "effective-go")),
			"cite is not offered for go.errors.1: it is offered renumber"},
		{"no rule", fixReq(nil, model.FixPick{Rule: "go.nope.1", Correction: model.CorrectOwner, Value: "ada"}),
			"no fix is offered for go.nope.1"},
		{"a source the book does not hold", fixReq(nil, cite("go.errors.2", "other")),
			"other is not a source the book holds"},
		{"a value it needs", fixReq(nil, model.FixPick{Rule: "go.errors.2", Correction: model.CorrectOwner}),
			"go.errors.2:owner needs a value: <name>"},
		{"a decision with nothing to stand on it", fixReq(clashWhy(), cite("go.errors.2", "effective-go")),
			"a decision is given, and only a renumber stands on one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, root := fixWorld(t)
			_, ref, err := coreapi.Fix(context.Background(), w.Ports(), changeAsk(root, "gragas fix"), tc.req)
			if err != nil || ref == nil {
				t.Fatalf("ref = %v, err = %v", ref, err)
			}
			if ref.Word() != model.Usage || ref.Observed() != tc.says {
				t.Errorf("refused %q: %q, want usage: %q", ref.Word(), ref.Observed(), tc.says)
			}
			if got := read(t, w, root, "book/language/go/rules/errors.yaml"); got != clashRules {
				t.Errorf("a refusal wrote the rules:\n%s", got)
			}
		})
	}
}
