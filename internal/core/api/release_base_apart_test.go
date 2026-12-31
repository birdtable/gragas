package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARuleApartTakesNoLockedStatementOfTheBasesOut: where the base's release
// holds a locked rule's statement of an entry, the release over it goes on
// holding it beside a rule apart from that one, and says so.
//
// Risk: a release's preset holds one value of a key, so the entry of the
// locked rule drops out of it and nobody is told.
func TestARuleApartTakesNoLockedStatementOfTheBasesOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lock    string
		below   bool
		inBase  bool
		ownLock bool
		// the rulebook's own rule is at another target and sorts first
		ownFirst bool
		holds    bool
		saysWho  string
	}{
		"a locked entry":                                {lock: "go.errors.1", holds: true, saysWho: "company"},
		"an entry that is not locked":                   {},
		"a lock of a layer below":                       {lock: "go.errors.1", below: true, holds: true, saysWho: "group"},
		"a rule of the layer between, apart":            {lock: "go.errors.1", below: true, inBase: true, holds: true, saysWho: "group"},
		"the base's own two apart, one of them locked":  {lock: "go.errors.1", inBase: true},
		"the same, an own rule at another target first": {lock: "go.errors.1", inBase: true, ownFirst: true},
		"the rulebook's own lock of its own rule":       {lock: "go.errors.1", ownLock: true, holds: true, saysWho: "company"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			apart := func(id model.RuleID, kind string, value int64) model.Rule {
				r := proveBookValue().Rules[0]
				r.ID, r.Pairs, r.Scope = id, nil, &model.RuleScope{Kinds: []string{kind}}
				r.Bindings[0].Value, r.Bindings[0].Pair, r.Bindings[0].PairPath = value, 0, ""
				return r
			}
			company := proveBookValue(testedAs(), func(b *model.Book) {
				b.Rules[0].Scope = &model.RuleScope{Kinds: []string{"service"}}
				b.Rules[0].Bindings[0].Value = int64(10)
				if c.inBase {
					b.Rules = append(b.Rules, apart("go.errors.4", "library", 20))
				}
				if c.below {
					b.Identity.Bases = []model.Base{{Name: "group", Version: "0.1.0", Source: fixtureParent,
						Fingerprint: model.Digest("t2:" + strings.Repeat("0", 64)), Lock: []string{c.lock}}}
					b.Identity.Base = &model.Base{Name: "group", Version: "0.1.0", Source: fixtureParent, Fingerprint: b.Identity.Bases[0].Fingerprint}
				}
			})
			company.Identity.Name, company.Identity.Version = "company", "0.9.0"
			base := porttest.BookFiles(company)
			if c.lock != "" && !c.below {
				base["rulebook.json"] = strings.Replace(base["rulebook.json"], "{", `{"lock":["`+c.lock+`"],`, 1)
			}
			base["pairs/go.errors.1/1/good.go"], base["pairs/go.errors.1/1/bad.go"] = "package x\n", "package x // bad\n"
			line := ""
			if c.ownLock {
				line = `"lock":["go.errors.3"],`
			}
			pw, releases := overTheBaseWith(t, base, func(b *model.Book) {
				b.Rules = nil
				if !c.inBase {
					b.Rules = []model.Rule{apart("go.errors.3", "library", 20)}
				}
				if c.ownFirst {
					first := apart("go.args.1", "cli", 30)
					first.Bindings[0].Target = model.TargetConfig
					b.Rules = []model.Rule{first}
				}
			}, line)
			plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if len(plan.Refused) > 0 {
				t.Fatalf("refused: %+v", plan.Refused)
			}
			var preset string
			for _, f := range plan.Files {
				if strings.HasPrefix(f.Path, "presets/") {
					preset += f.Path + ": " + string(f.Data) + "\n"
				}
			}
			// the stand-in writes an entry's key and severity, no value
			if strings.Contains(preset, "wrap-errors") != c.holds {
				t.Errorf("the release's preset, want wrap-errors there %t:\n%s", c.holds, preset)
			}
			told := strings.Join(plan.Told, "\n")
			want := "which the rulebook " + c.saysWho + " locks"
			if c.saysWho == "" && strings.Contains(told, "locks") || c.saysWho != "" && !strings.Contains(told, want) {
				t.Errorf("the release says %q, want %q", told, want)
			}
		})
	}
}

// TestALockedRuleOnTrialTakesNoActiveStatementOut: a locked rule of the base
// on trial, apart from an own rule that is active, is left out of the release's
// preset and the release says so; beside an own rule on trial it stands.
//
// Risk: a lock lets a trial take an active check away (S8).
func TestALockedRuleOnTrialTakesNoActiveStatementOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		own         model.Status
		holds, said string
	}{
		"an own active rule": {own: model.Active, holds: "wrap-errors warning",
			said: "leaves out what go.errors.1 says, which the rulebook company locks: the rule is on trial, and go.errors.3, active and apart from it,"},
		"an own rule on trial": {own: model.Trial, holds: "wrap-errors error",
			said: "holds what go.errors.1 says, which the rulebook company locks"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			apart := func(id model.RuleID, kind string, status model.Status, severity model.Severity) model.Rule {
				r := proveBookValue().Rules[0]
				r.ID, r.Pairs, r.Scope, r.Status = id, nil, &model.RuleScope{Kinds: []string{kind}}, status
				r.Bindings[0].Severity, r.Bindings[0].Pair, r.Bindings[0].PairPath = severity, 0, ""
				return r
			}
			company := proveBookValue(testedAs(), func(b *model.Book) {
				b.Rules[0].Scope, b.Rules[0].Status = &model.RuleScope{Kinds: []string{"service"}}, model.Trial
			})
			company.Identity.Name, company.Identity.Version = "company", "0.9.0"
			base := porttest.BookFiles(company)
			base["rulebook.json"] = strings.Replace(base["rulebook.json"], "{", `{"lock":["go.errors.1"],`, 1)
			base["pairs/go.errors.1/1/good.go"], base["pairs/go.errors.1/1/bad.go"] = "package x\n", "package x // bad\n"
			pw, releases := overTheBase(t, base, func(b *model.Book) {
				b.Rules = []model.Rule{apart("go.errors.3", "library", c.own, model.SeverityWarning)}
			})
			plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if len(plan.Refused) > 0 {
				t.Fatalf("refused: %+v", plan.Refused)
			}
			var preset string
			for _, f := range plan.Files {
				if strings.HasPrefix(f.Path, "presets/") {
					preset += f.Path + ": " + string(f.Data) + "\n"
				}
			}
			if !strings.Contains(preset, c.holds) || strings.Count(preset, "wrap-errors") != 1 {
				t.Errorf("the release's preset, want one wrap-errors at %s:\n%s", c.holds, preset)
			}
			if told := strings.Join(plan.Told, "\n"); !strings.Contains(told, c.said) {
				t.Errorf("the release says %q, want %q", told, c.said)
			}
		})
	}
}

// TestADecisionForTheBasesRuleLeavesItsValueInThePreset: an own rule declares
// a conflict with a rule of the base, and the decision that settles it names
// the winner, whose value the release's preset holds.
//
// Risk: the relation's load is mended and the own value ships all the same.
func TestADecisionForTheBasesRuleLeavesItsValueInThePreset(t *testing.T) {
	t.Parallel()
	for winner, want := range map[string]string{"go.errors.1": "wrap-errors error", "go.errors.3": "wrap-errors warning"} {
		t.Run(winner, func(t *testing.T) {
			t.Parallel()
			company := proveBookValue(testedAs())
			company.Identity.Name, company.Identity.Version = "company", "0.9.0"
			base := porttest.BookFiles(company)
			base["pairs/go.errors.1/1/good.go"], base["pairs/go.errors.1/1/bad.go"] = "package x\n", "package x // bad\n"
			own := proveBookValue().Rules[0]
			own.ID, own.Pairs = "go.errors.3", nil
			own.Relations = &model.Relations{Conflicts: []model.RuleID{"go.errors.1"}}
			own.Bindings[0].Severity, own.Bindings[0].Pair, own.Bindings[0].PairPath = model.SeverityWarning, 0, ""
			pw, releases := overTheBase(t, base, func(b *model.Book) {
				b.Rules = []model.Rule{own}
				b.Decisions = []model.Decision{{Slug: "one-wins", Title: "One", Text: "One wins.", Who: "Ada", Date: "2026-11-29",
					Cites: &model.Cites{Bindings: []string{winner + " lint-a wrap-errors"}}}}
			})
			plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			if len(plan.Refused) > 0 {
				t.Fatalf("refused: %+v", plan.Refused)
			}
			var preset string
			for _, f := range plan.Files {
				if strings.HasPrefix(f.Path, "presets/") {
					preset += f.Path + ": " + string(f.Data) + "\n"
				}
			}
			if !strings.Contains(preset, want) || strings.Count(preset, "wrap-errors") != 1 {
				t.Errorf("the release's preset, want %s alone:\n%s", want, preset)
			}
		})
	}
}
