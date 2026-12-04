package coreapi_test

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pairWorld is ruleWorld's book with more files seeded beside it, such as the
// examples a pair is made from.
func pairWorld(t *testing.T, more map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": bookRules, "book/language/go/guide.md": ruleGuide,
	}
	maps.Copy(files, more)
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

func pairReq() model.AddPair {
	return model.AddPair{ID: "go.errors.1", Target: "config", Good: "ex/good.json", Bad: "ex/bad.json"}
}

// examples are the files a pair is made from, at the root.
func examples() map[string]string {
	return map[string]string{"ex/good.json": "{\"wrap\": true}\n", "ex/bad.json": "{\"wrap\": false}\n", "ex/bad.yaml": "wrap: false\n"}
}

// TestRulePairWritesTheExamplesWhereProveReadsThemAndASecondRunHasNothingToDo:
// the rule lists pair 1, its files are copied into the rulebook's pairs/
// folder, and the same pair again writes nothing. Risk: examples written where
// prove never looks, or a pair listed twice.
func TestRulePairWritesTheExamplesWhereProveReadsThemAndASecondRunHasNothingToDo(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ex := examples()
	w, root := pairWorld(t, ex)
	c, ref, err := coreapi.RulePair(ctx, w.Ports(), changeAsk(root, "gragas rule pair"), pairReq())
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(ctx, ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q nothing=%v (%v)", out.Word, out.Nothing, out.Cause)
	}
	for p, want := range map[string]string{"book/pairs/go.errors.1/1/good.json": ex["ex/good.json"], "book/pairs/go.errors.1/1/bad.json": ex["ex/bad.json"]} {
		if got := read(t, w, root, p); got != want {
			t.Errorf("%s = %q, want %q", p, got, want)
		}
	}
	if got := read(t, w, root, "book/language/go/rules/errors.yaml"); !strings.Contains(got, "pairs:") || !strings.Contains(got, "number: 1") || !strings.Contains(got, "target: config") {
		t.Errorf("the rules file lists no pair 1:\n%s", got)
	}
	again, ref, err := coreapi.RulePair(ctx, w.Ports(), runTwo(changeAsk(root, "gragas rule pair")), pairReq())
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := again.Apply(ctx, ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("the repeat ended %q nothing=%v; want nothing to do", out.Word, out.Nothing)
	}
	if n := strings.Count(read(t, w, root, "book/history.jsonl"), "\n"); n != 1 {
		t.Errorf("history has %d lines; want the one pair", n)
	}
}

// TestRulePairRefusesExamplesItCannotPlace: two extensions, a file that is not
// there, one outside the repository, and a number whose folder holds another
// pair's files are each refused with a hint. Risk: a pair prove cannot read,
// or another pair's examples written over.
func TestRulePairRefusesExamplesItCannotPlace(t *testing.T) {
	t.Parallel()
	held := map[string]string{"book/pairs/go.errors.1/2/good.json": "{}\n", "book/pairs/go.errors.1/2/bad.json": "[]\n"}
	maps.Copy(held, examples())
	for name, edit := range map[string]func(*model.AddPair){
		"two extensions": func(r *model.AddPair) { r.Bad = "ex/bad.yaml" },
		"not there":      func(r *model.AddPair) { r.Good = "ex/none.json" },
		"outside":        func(r *model.AddPair) { r.Good = "../good.json" },
		"no extension":   func(r *model.AddPair) { r.Good = "ex/good" },
		"held number":    func(r *model.AddPair) { r.Number = 2 },
	} {
		w, root := pairWorld(t, held)
		req := pairReq()
		edit(&req)
		_, ref, err := coreapi.RulePair(context.Background(), w.Ports(), changeAsk(root, "gragas rule pair"), req)
		if err != nil || ref == nil || ref.Hint() == "" {
			t.Errorf("%s: ref = %v, err = %v; want a refusal with a hint", name, ref, err)
		}
	}
	w, root := pairWorld(t, held)
	c, ref, err := coreapi.RulePair(context.Background(), w.Ports(), changeAsk(root, "gragas rule pair"), pairReq())
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := c.Apply(context.Background(), ""); out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	if read(t, w, root, "book/pairs/go.errors.1/3/good.json") == "" {
		t.Error("with folder 2 there and unlisted, the next free pair is not 3")
	}
}

// TestABindingsPairPathIsHeldToTheFixture: a pair path that climbs out of
// the fixture is refused before anything is planned. Risk: a path prove
// would refuse at its run, written into the rules file.
func TestABindingsPairPathIsHeldToTheFixture(t *testing.T) {
	t.Parallel()
	w, root := ruleWorld(t)
	b := model.Binding{Tool: "lint-a", Target: "config", Key: "wrap", Value: true, Severity: model.SeverityError, Rung: 1, RunPoint: "commit", Pair: 1, PairPath: "../bad.go"}
	_, ref, err := coreapi.Bind(context.Background(), w.Ports(), coreapi.OverlayAsk{ChangeAsk: changeAsk(root, "gragas bind")}, model.BindRule{ID: "go.errors.1", Binding: b})
	if err != nil || ref == nil || !strings.Contains(ref.Observed(), "../bad.go") {
		t.Errorf("ref = %v, err = %v; want a refusal naming the path", ref, err)
	}
	at := "/abs/bad.go"
	_, ref, err = coreapi.Rebind(context.Background(), w.Ports(), coreapi.OverlayAsk{ChangeAsk: changeAsk(root, "gragas rebind")},
		model.RebindRule{ID: "go.errors.1", Tool: "lint-a", Target: "config", Key: "wrap", PairPath: &at})
	if err != nil || ref == nil || !strings.Contains(ref.Observed(), at) {
		t.Errorf("rebind: ref = %v, err = %v; want a refusal naming the path", ref, err)
	}
}
