package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

func effectiveGo() model.NewSource {
	return model.NewSource{Slug: "effective-go", Kind: "guide", Title: "Effective Go", Locator: "https://go.dev/doc/effective_go"}
}

// TestSourceNewAddsOneLineThatARuleCanCite: the source is one line of
// sources.jsonl and one entry, a second of its slug is refused, and rule edit
// then cites it beside nothing it takes away.
// Risk: a source is written that no rule can cite, or a slug is held twice.
func TestSourceNewAddsOneLineThatARuleCanCite(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA)
	ctx, ask := context.Background(), model.ChangeAsk{Root: root}
	plan, err := coreapi.PlanSourceNew(ctx, p, ask, "me", barred, effectiveGo())
	ruleApplied(t, p, root, plan, err)
	got, _ := w.File(root, "sources.jsonl")
	want := `{"kind":"guide","locator":"https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go"}` + "\n"
	if got != want {
		t.Errorf("sources.jsonl is %q, want %q", got, want)
	}
	if _, err := coreapi.PlanSourceNew(ctx, p, ask, "me", barred, effectiveGo()); err == nil || !strings.Contains(err.Error(), "holds the source effective-go already") {
		t.Errorf("a slug the book holds: %v", err)
	}
	cite := model.EditStoredRule{ID: "go.style.1", Sources: []string{"effective-go"}}
	plan, err = coreapi.PlanRuleEdit(ctx, p, ask, "me", barred, cite)
	ruleApplied(t, p, root, plan, err)
	rules, _ := w.File(root, rulesAt)
	if !strings.Contains(rules, `"sources":[{"ref":"effective-go","backs":"statement"}]`) {
		t.Errorf("the rule does not cite the source:\n%s", rules)
	}
	if _, err := coreapi.PlanRuleEdit(ctx, p, ask, "me", barred, cite); err == nil || !strings.Contains(err.Error(), "holds these values already") {
		t.Errorf("a source cited already: %v", err)
	}
}

// TestCitingASourceThatIsNotHeldNamesTheNearOne: the refusal names the held
// slug that is a slip away, and gives the command that records the typed one.
// Risk: a mistyped slug leads a person to record the same source twice.
func TestCitingASourceThatIsNotHeldNamesTheNearOne(t *testing.T) {
	t.Parallel()
	_, p, root := ruleStoreWorld(t, ruleLineA)
	ctx, ask := context.Background(), model.ChangeAsk{Root: root}
	plan, err := coreapi.PlanSourceNew(ctx, p, ask, "me", barred, effectiveGo())
	ruleApplied(t, p, root, plan, err)
	_, err = coreapi.PlanRuleEdit(ctx, p, ask, "me", barred, model.EditStoredRule{ID: "go.style.1", Sources: []string{"efective-go"}})
	var r *model.RuleRefused
	if !errors.As(err, &r) || !strings.Contains(r.Msg, "near it: effective-go") || !strings.Contains(r.Hint, "gragas source new --slug efective-go ") {
		t.Errorf("got %+v, %v", r, err)
	}
}

// TestDecisionNewIsOneADecisionStepCanStandOn: the line holds each column a
// decision has, its lists empty, and a decision that rejected nothing is
// refused.
// Risk: the line is one the store does not load, so no rule can be promoted.
func TestDecisionNewIsOneADecisionStepCanStandOn(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA)
	ctx, ask := context.Background(), model.ChangeAsk{Root: root}
	req := model.NewDecisionRecord{Slug: "wrap", Title: "Wrap", Text: "It keeps the cause.", Rejected: []string{"return bare"}}
	plan, err := coreapi.PlanDecisionNew(ctx, p, ask, "A Person <a@example.test>", barred, req)
	ruleApplied(t, p, root, plan, err)
	got, _ := w.File(root, "decisions.jsonl")
	for _, part := range []string{`"decision_id":"wrap"`, `"rejected":["return bare"]`, `"cited_sources":[]`, `"cited_rules":[]`, `"cited_bindings":[]`, `"who":"A Person"`, `"decided_on":"`} {
		if !strings.Contains(got, part) {
			t.Errorf("decisions.jsonl has no %s:\n%s", part, got)
		}
	}
	if history, _ := w.File(root, "history.jsonl"); !strings.Contains(history, "a@example.test") {
		t.Errorf("history.jsonl does not name who made the change:\n%s", history)
	}
	req.Slug, req.Rejected = "other", nil
	if _, err := coreapi.PlanDecisionNew(ctx, p, ask, "me", barred, req); err == nil || !strings.Contains(err.Error(), "an option it did not take") {
		t.Errorf("a decision that rejected nothing: %v", err)
	}
}
