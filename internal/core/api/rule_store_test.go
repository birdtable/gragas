package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

func ruleStoreAt() time.Time { return time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC) }

const ruleLineA = `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"go.style.1","statement":"Wrap errors.","status":"active","strength":"must"}` + "\n"
const ruleLineB = `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"go.style.2","statement":"Name returns.","status":"active","strength":"should"}` + "\n"

func ruleStoreWorld(t *testing.T, rules string) (*porttesting.World, port.Ports, model.Root) {
	t.Helper()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	w.Instant(ruleStoreAt())
	files := map[string]string{"history.jsonl": "", "rulebook.jsonl": "{}\n"}
	if rules != "" {
		files["rules.jsonl"] = rules
	}
	return w, w.Ports(), w.Seed("/book", files)
}

func ruleApplied(t *testing.T, p port.Ports, root model.Root, plan *model.RuleStorePlan, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if err := coreapi.ApplyRuleStore(context.Background(), p, root, plan); err != nil {
		t.Fatal(err)
	}
}

// TestRuleNewAddsOneRuleLineAndOneHistoryEntry: a new rule is the next of its
// concern, proposed and authored, and the plan writes one line to rules.jsonl
// and one entry to history.jsonl; the store was loaded with both.
// Risk: the plan rewrites the rules file, takes a number already in use, or
// writes no entry, so the diff is more than one rule line and one entry.
func TestRuleNewAddsOneRuleLineAndOneHistoryEntry(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA+ruleLineB)
	plan, err := coreapi.PlanRuleNew(context.Background(), p, root, "me@example.org", ruleStoreAt(), model.NewStoredRule{Part: "go", Concern: "style", Statement: "Wrap errors.", Strength: model.Must})
	ruleApplied(t, p, root, plan, err)
	rules, _ := w.File(root, "rules.jsonl")
	want := ruleLineA + ruleLineB + `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"go.style.3","statement":"Wrap errors.","status":"proposed","strength":"must"}` + "\n"
	if rules != want {
		t.Errorf("rules.jsonl is\n%s\nwant\n%s", rules, want)
	}
	hist, _ := w.File(root, "history.jsonl")
	if n := strings.Count(hist, "\n"); n != 1 {
		t.Fatalf("history.jsonl has %d lines, want 1:\n%s", n, hist)
	}
	e := release.ReadFile([]byte(hist)).Entries
	if len(e) != 1 || e[0].Kind != "new" || e[0].Entity != "rule:go.style.3" || e[0].Before != nil || e[0].After.Status != model.Proposed {
		t.Errorf("the entry is %+v", e)
	}
	loads := w.StoreLoaded()
	if len(loads) == 0 || !strings.Contains(string(loads[len(loads)-1].Files[0].Data)+string(loads[len(loads)-1].Files[len(loads[len(loads)-1].Files)-1].Data), "go.style.3") {
		t.Errorf("the plan did not load the rulebook with the new rule: %d loads", len(loads))
	}
}

// TestRuleEditAndRetireEachAppendTheirEntryAndTouchOneLine: edit and retire
// rewrite the one line of their rule and leave every other line as it was, and
// each appends an entry that names the entry before it.
// Risk: a rewrite changes a neighbouring line, or an entry does not chain, so
// the history guard refuses the book.
func TestRuleEditAndRetireEachAppendTheirEntryAndTouchOneLine(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA+ruleLineB)
	ctx := context.Background()
	st := "Wrap every error."
	plan, err := coreapi.PlanRuleEdit(ctx, p, root, "me", ruleStoreAt(), model.EditStoredRule{ID: "go.style.1", Statement: &st})
	ruleApplied(t, p, root, plan, err)
	plan, err = coreapi.PlanRuleRetire(ctx, p, root, "me", ruleStoreAt(), model.RetireStoredRule{ID: "go.style.2", ReplacedBy: "go.style.1"})
	ruleApplied(t, p, root, plan, err)
	rules, _ := w.File(root, "rules.jsonl")
	lines := strings.SplitAfter(rules, "\n")
	if len(lines) != 3 || !strings.Contains(lines[0], `"statement":"Wrap every error."`) || !strings.Contains(lines[1], `"status":"retired"`) || !strings.Contains(lines[1], `"replaced_by_rule_id":"go.style.1"`) {
		t.Fatalf("rules.jsonl is\n%s", rules)
	}
	hist, _ := w.File(root, "history.jsonl")
	chain := release.ReadFile([]byte(hist))
	if len(chain.Entries) != 2 || len(chain.Findings) != 0 || chain.Entries[1].Previous != chain.Entries[0].Digest {
		t.Fatalf("the chain is %+v", chain)
	}
	r := chain.Entries[1]
	if r.Kind != "retire" || r.Before == nil || r.Before.Status != model.Active || r.After.Status != model.Retired {
		t.Errorf("the retire entry is %+v", r)
	}
}

// TestARulePlanIsAppliedOnlyToTheFilesItRead: a file that changed after the
// plan was made refuses the apply and nothing is written.
// Risk: the apply writes over a person's edit made since the plan.
func TestARulePlanIsAppliedOnlyToTheFilesItRead(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA)
	plan, err := coreapi.PlanRuleNew(context.Background(), p, root, "me", ruleStoreAt(), model.NewStoredRule{Part: "go", Concern: "style", Statement: "S.", Strength: model.May})
	if err != nil {
		t.Fatal(err)
	}
	w.Seed("/book", map[string]string{"history.jsonl": "", "rules.jsonl": ruleLineA + ruleLineB})
	var refused *model.RuleRefused
	if err := coreapi.ApplyRuleStore(context.Background(), p, root, plan); !errors.As(err, &refused) {
		t.Fatalf("apply answered %v, want a refusal", err)
	}
	if got, _ := w.File(root, "rules.jsonl"); got != ruleLineA+ruleLineB {
		t.Errorf("rules.jsonl was written: %s", got)
	}
}

// TestRuleRequestsTheStateDoesNotAllowAreRefused: a part that is not a slug,
// a rule that is not there and a rule retired already are each a refusal that
// writes nothing.
// Risk: a request that cannot be planned plans anyway, or fails with no hint.
func TestRuleRequestsTheStateDoesNotAllowAreRefused(t *testing.T) {
	t.Parallel()
	_, p, root := ruleStoreWorld(t, strings.Replace(ruleLineA, `"active"`, `"retired"`, 1))
	ctx := context.Background()
	_, e1 := coreapi.PlanRuleNew(ctx, p, root, "me", ruleStoreAt(), model.NewStoredRule{Part: "Go!", Concern: "style", Statement: "S.", Strength: model.May})
	_, e2 := coreapi.PlanRuleRetire(ctx, p, root, "me", ruleStoreAt(), model.RetireStoredRule{ID: "go.style.9"})
	_, e3 := coreapi.PlanRuleRetire(ctx, p, root, "me", ruleStoreAt(), model.RetireStoredRule{ID: "go.style.1"})
	for i, err := range []error{e1, e2, e3} {
		var r *model.RuleRefused
		if !errors.As(err, &r) || r.Hint == "" {
			t.Errorf("request %d answered %v, want a refusal with a hint", i+1, err)
		}
	}
}

// TestAFailedSecondWritePutsTheRuleLineBack: when history.jsonl cannot be
// written, rules.jsonl is put back as the plan read it, so the plan leaves a
// rule line neither with its entry nor without one.
// Risk: a failed second write leaves a rule in the rulebook that no history
// entry accounts for.
func TestAFailedSecondWritePutsTheRuleLineBack(t *testing.T) {
	t.Parallel()
	w, p, root := ruleStoreWorld(t, ruleLineA)
	plan, err := coreapi.PlanRuleNew(context.Background(), p, root, "me@example.org", ruleStoreAt(), model.NewStoredRule{Part: "go", Concern: "style", Statement: "Wrap errors.", Strength: model.Must})
	if err != nil {
		t.Fatal(err)
	}
	disk := errors.New("the disk is full")
	w.WriteFails("history.jsonl", disk)
	err = coreapi.ApplyRuleStore(context.Background(), p, root, plan)
	if !errors.Is(err, disk) {
		t.Fatalf("the apply answered %v, want the write's own error", err)
	}
	if rules, _ := w.File(root, "rules.jsonl"); rules != ruleLineA {
		t.Errorf("rules.jsonl is\n%s\nwant it as the plan read it\n%s", rules, ruleLineA)
	}
	if hist, _ := w.File(root, "history.jsonl"); hist != "" {
		t.Errorf("history.jsonl is %q, want empty", hist)
	}
}

// TestARuleApplyIsOneRunOfTheFileJournal: both files are written in one run
// that ends done, so a kill between them leaves an open run for recover.
// Risk: the two files are written outside the journal, and a kill between
// them leaves a rule with no entry that nothing rolls back.
func TestARuleApplyIsOneRunOfTheFileJournal(t *testing.T) {
	t.Parallel()
	_, p, root := ruleStoreWorld(t, ruleLineA)
	plan, err := coreapi.PlanRuleNew(context.Background(), p, root, "me@example.org", ruleStoreAt(), model.NewStoredRule{Part: "go", Concern: "style", Statement: "Wrap errors.", Strength: model.Must})
	ruleApplied(t, p, root, plan, err)
	runs, err := p.FileJournal.Runs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Outcome != "done" {
		t.Fatalf("the journal holds %+v, want one run, done", runs)
	}
}

// TestRuleEditKeepsTheDatesOfTheLine: a line's two dates are the rule's own,
// and an edit of its words leaves them as they were.
// Risk: the editor's row holds fewer members than the table, so a rewrite
// drops a date, and its finding with it, or refuses the line.
func TestRuleEditKeepsTheDatesOfTheLine(t *testing.T) {
	t.Parallel()
	dated := `{"origin":"authored","replaced_by_rule_id":null,"review_by":"2027-03-01","rule_id":"go.style.1","statement":"Wrap errors.","status":"active","strength":"must","zero_by":"2027-06-01"}` + "\n"
	w, p, root := ruleStoreWorld(t, dated)
	st := "Wrap every error."
	plan, err := coreapi.PlanRuleEdit(context.Background(), p, root, "me", ruleStoreAt(), model.EditStoredRule{ID: "go.style.1", Statement: &st})
	ruleApplied(t, p, root, plan, err)
	rules, _ := w.File(root, "rules.jsonl")
	if want := strings.Replace(dated, "Wrap errors.", st, 1); rules != want {
		t.Errorf("rules.jsonl is\n%s\nwant\n%s", rules, want)
	}
}

// TestRuleEditSaysWhatMoved: the entry of an edit carries the rule's whole
// lifecycle before and after, the owner among it, and the digests of the words
// that moved; the owner is changed in rule_tags.jsonl alone.
// Risk: an edit leaves "proposed -> proposed" behind, so no guard can tell
// which fields it covers.
func TestRuleEditSaysWhatMoved(t *testing.T) {
	t.Parallel()
	const (
		tagRows = `{"dimension_id":"owner","tag_id":"owner.ann"}` + "\n" + `{"dimension_id":"owner","tag_id":"owner.bo"}` + "\n" + `{"dimension_id":"kind","tag_id":"kind.cli"}` + "\n"
		filed   = `{"rule_id":"go.style.1","tag_id":"kind.cli"}` + "\n" + `{"rule_id":"go.style.1","tag_id":"owner.ann"}` + "\n" + `{"rule_id":"go.style.2","tag_id":"owner.ann"}` + "\n"
	)
	w, p, root := ruleStoreWorld(t, ruleLineA+ruleLineB)
	w.Seed("/book", map[string]string{"history.jsonl": "", "rulebook.jsonl": "{}\n", "rules.jsonl": ruleLineA + ruleLineB, "tags.jsonl": tagRows, "rule_tags.jsonl": filed})
	st, owner, day, none := "Wrap every error.", "bo", "2027-06-01", ""
	entry := func() release.HistoryEntry {
		t.Helper()
		hist, _ := w.File(root, "history.jsonl")
		all := release.ReadFile([]byte(hist)).Entries
		return all[len(all)-1]
	}
	edit := func(req model.EditStoredRule) {
		t.Helper()
		req.ID = "go.style.1"
		plan, err := coreapi.PlanRuleEdit(context.Background(), p, root, "me", ruleStoreAt(), req)
		ruleApplied(t, p, root, plan, err)
	}

	edit(model.EditStoredRule{Statement: &st})
	of := func(v string) model.Digest { return model.Digest(digest.Prefixed([]byte(v))) }
	e := entry()
	kept := model.Lifecycle{Status: model.Active, Owner: "ann"}
	if want := []model.FieldChange{{Field: "statement", Before: of("Wrap errors."), After: of(st)}}; !slices.Equal(e.Changed, want) || *e.Before != kept || e.After != kept {
		t.Errorf("a statement edit left %+v, %+v, %+v", e.Changed, *e.Before, e.After)
	}

	edit(model.EditStoredRule{Owner: &owner, ReviewBy: &day, ZeroBy: &day})
	e = entry()
	if want := (model.Lifecycle{Status: model.Active, Owner: "bo", ReviewBy: day, ZeroBy: day}); e.After != want || *e.Before != kept || e.Changed != nil {
		t.Errorf("an owner and date edit left %+v, %+v, %+v", e.Changed, *e.Before, e.After)
	}
	if got, _ := w.File(root, "rule_tags.jsonl"); got != strings.Replace(filed, `"go.style.1","tag_id":"owner.ann"`, `"go.style.1","tag_id":"owner.bo"`, 1) {
		t.Errorf("rule_tags.jsonl is\n%s", got)
	}
	if want := `rule edit go.style.1 --rule-owner bo --review-by 2027-06-01 --zero-by 2027-06-01`; e.Command != want {
		t.Errorf("the command is %q, want %q", e.Command, want)
	}

	edit(model.EditStoredRule{Owner: &none, ZeroBy: &none})
	if got, want := entry().After, (model.Lifecycle{Status: model.Active, ReviewBy: day}); got != want {
		t.Errorf("after taking two away the lifecycle is %+v, want %+v", got, want)
	}

	nobody, soon, same := "cy", "soon", st
	for _, bad := range []model.EditStoredRule{{Owner: &nobody}, {ReviewBy: &soon}, {Statement: &same}} {
		bad.ID = "go.style.1"
		var refused *model.RuleRefused
		if _, err := coreapi.PlanRuleEdit(context.Background(), p, root, "me", ruleStoreAt(), bad); !errors.As(err, &refused) {
			t.Errorf("%+v: got %v, want a refusal", bad, err)
		}
	}
}
