package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

const governedRow = `{"trial_releases":2,"owners":[{"checker_publishers":false,"owner_id":"ada"},{"checker_publishers":true,"owner_id":"bob"}]}` + "\n"

// governWorld is a rulebook with governedRow and one decision, longer.
func governWorld(t *testing.T) (*porttesting.World, port.Ports, model.Root) {
	t.Helper()
	w := porttesting.NewWorld(t)
	w.SeedStore(porttesting.StoreSeed{})
	w.Instant(ruleStoreAt())
	p := w.Ports()
	root := w.Seed("/book", map[string]string{"history.jsonl": "", "rulebook.json": governedRow, rulesAt: ruleLineA})
	req := model.NewDecisionRecord{Slug: "longer", Title: "Longer", Text: "A release is a week.", Rejected: []string{"keep it"}}
	plan, err := coreapi.PlanDecisionNew(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, req)
	ruleApplied(t, p, root, plan, err)
	return w, p, root
}

// TestDecisionGovernWritesTheFieldAndTheEntryTheGateTakes: the field changes
// in rulebook.json, history.jsonl gets one entry that names the decision, and
// the gate, which lists the same change made by hand, takes it. The store is
// loaded with the new row.
// Risk: the command writes a change the gate then lists, or an entry the
// history cannot read.
func TestDecisionGovernWritesTheFieldAndTheEntryTheGateTakes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		field, value, row string
		before, after     model.Governance
	}{
		{"trial_releases", "9", `"trial_releases": 9`,
			model.Governance{TrialReleases: 2, CheckerPublishers: []string{"bob"}},
			model.Governance{TrialReleases: 9, CheckerPublishers: []string{"bob"}}},
		{"checker_publishers", "bob,ada", `"checker_publishers": true`,
			model.Governance{TrialReleases: 2, CheckerPublishers: []string{"bob"}},
			model.Governance{TrialReleases: 2, CheckerPublishers: []string{"ada", "bob"}}},
	} {
		w, p, root := governWorld(t)
		base, _ := w.File(root, "history.jsonl")
		req := model.GovernRulebook{Decision: "longer", Field: tc.field, Value: tc.value}
		plan, err := coreapi.PlanDecisionGovern(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, req)
		ruleApplied(t, p, root, plan, err)
		if row, _ := w.File(root, "rulebook.json"); !strings.Contains(row, tc.row) {
			t.Errorf("%s: rulebook.json has no %s:\n%s", tc.field, tc.row, row)
		}
		history, _ := w.File(root, "history.jsonl")
		c := release.ReadFile([]byte(history))
		if len(c.Skipped) != 0 || len(c.Entries) != 2 {
			t.Fatalf("%s: %d entries, skipped %+v:\n%s", tc.field, len(c.Entries), c.Skipped, history)
		}
		if e := c.Entries[1]; e.Entity != "governance:"+tc.field || e.Decision != "longer" || e.Kind != "govern" {
			t.Errorf("%s: the entry is %+v", tc.field, e)
		}
		in := release.GateIn{HistoryFile: "history.jsonl", History: []byte(history), BaseHistory: []byte(base)}
		in.Base.Identity.Governance, in.Book.Identity.Governance = tc.before, tc.after
		in.Book.Decisions = []model.Decision{{Slug: "longer"}}
		if got := release.Gate(in); len(got) != 0 {
			t.Errorf("%s: the gate lists %+v", tc.field, got)
		}
		in.History = []byte(base)
		if got := release.Gate(in); len(got) != 1 || got[0].Kind != model.GateGovernance {
			t.Errorf("%s by hand: %+v, want the governance finding", tc.field, got)
		}
		loads := w.StoreLoaded()
		var rows string
		for _, f := range loads[len(loads)-1].Files {
			rows += string(f.Data)
		}
		row, _ := w.File(root, "rulebook.json")
		if !strings.Contains(rows, strings.ReplaceAll(strings.TrimSpace(row), "\n", " ")) {
			t.Errorf("%s: the store was not loaded with the new row:\n%s", tc.field, rows)
		}
	}
}

// TestDecisionGovernRefuses: what it will not write, with the reason.
// Risk: a change on no decision, or a value the rulebook cannot hold.
func TestDecisionGovernRefuses(t *testing.T) {
	t.Parallel()
	_, p, root := governWorld(t)
	for _, tc := range []struct {
		req  model.GovernRulebook
		says string
	}{
		{model.GovernRulebook{Decision: "", Field: "trial_releases", Value: "9"}, "--decision"},
		{model.GovernRulebook{Decision: "other", Field: "trial_releases", Value: "9"}, "holds no decision other"},
		{model.GovernRulebook{Decision: "longer", Field: "trial", Value: "9"}, "is no field of the governance"},
		{model.GovernRulebook{Decision: "longer", Field: "trial_releases", Value: "1\n2"}, "the value is on one line"},
		{model.GovernRulebook{Decision: "longer", Field: "trial_releases", Value: "-1"}, "is no value of governance.trial_releases"},
		{model.GovernRulebook{Decision: "longer", Field: "decision_required", Value: "yes"}, "is no value of governance.decision_required"},
		{model.GovernRulebook{Decision: "longer", Field: "checker_publishers", Value: "eve"}, "is no value of governance.checker_publishers"},
		{model.GovernRulebook{Decision: "longer", Field: "trial_releases", Value: "2"}, "is that already"},
	} {
		_, err := coreapi.PlanDecisionGovern(context.Background(), p, model.ChangeAsk{Root: root}, "me", barred, tc.req)
		if err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%+v: %v, want %q", tc.req, err, tc.says)
		}
		if r, ok := errors.AsType[*model.RuleRefused](err); !ok || r.Hint == "" {
			t.Errorf("%+v: %v is no refusal with a hint", tc.req, err)
		}
	}
}
