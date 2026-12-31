package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ownComputed is a must own rule that binds a key gragas computes itself.
func ownComputed() model.Book {
	return model.Book{Rules: []model.Rule{{
		ID: "acme.errors.1", Own: true, Status: model.Active, Strength: model.Must,
		Bindings: []model.Binding{{Tool: audit.Program, Key: audit.KeyLink}},
	}}}
}

// TestAnOwnRuleIsJudgedAsARuleOfAFollowedPart: an own rule needs no part of
// the pin's tags, so the key gragas computes is checked under it, and what is
// weakened for it since the merge base is in force.
//
// Risk: a project's own must rule is judged by nothing and no line says so.
func TestAnOwnRuleIsJudgedAsARuleOfAFollowedPart(t *testing.T) {
	t.Parallel()
	b, parts := ownComputed(), []string{"go"}
	if got := repoRules(b, parts)[audit.KeyLink]; got != "acme.errors.1" {
		t.Errorf("the key is checked under %q", got)
	}
	if got := mustRules(b, parts, nil, func(string) (string, bool) { return "", false })[audit.KeyLink]; !slices.Contains(got, "acme.errors.1") {
		t.Errorf("the must rules of the key are %v", got)
	}
	l := project.Loaded{Pin: model.Pin{Tags: []string{"part:go"}, Name: "acme"}}
	if !(baseRules{book: b}).inForce(l, "acme.errors.1") {
		t.Error("the own rule is not in force at the merge base checks")
	}
}

// TestAnOwnRuleMayNotPassUnderAnAlias: each alias of an own rule is held as
// its id is, and the rulebook's aliases and parts are held to.
//
// Risk: the project's rule is found under the rulebook's id.
func TestAnOwnRuleMayNotPassUnderAnAlias(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Rules:     []model.Rule{{ID: "go.errors.1", Aliases: []model.RuleID{"acme.old.1"}}},
		Structure: model.Structure{Layers: []model.Layer{{Parts: []model.Part{{Slug: "go"}}}}},
	}
	for alias, want := range map[model.RuleID]string{"go.errors.1": "go.errors.1", "acme.old.1": "acme.old.1", "other.errors.1": "does not start with"} {
		err := ownFaults([]model.Rule{{ID: "acme.errors.1", Aliases: []model.RuleID{alias}}}, "acme", book)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("alias %s: %v", alias, err)
		}
	}
	if err := ownFaults([]model.Rule{{ID: "acme.errors.1", Replaces: &model.Replaces{Rule: "acme.old.1", Reason: "r"}}}, "acme", book); err != nil {
		t.Errorf("replaces by an alias: %v", err)
	}
	own := model.Book{Rules: []model.Rule{{ID: "acme.errors.1", Own: true, Status: model.Active, Replaces: &model.Replaces{Rule: "acme.old.1", Reason: "r"}}}}
	if _, replaced := withOwn(book, own); len(replaced) != 1 || replaced[0].rule.ID != "go.errors.1" {
		t.Errorf("replaces by an alias leaves %v replaced", replaced)
	}
}

// TestOnlyAnActiveOwnRuleReplaces: the rulebook's rule stays where the own
// rule that would replace it is a draft, on trial or retired, on both paths,
// and check says that a draft's or a trial one's does not hold yet.
//
// Risk: a rule is switched off and nothing holds in its place.
func TestOnlyAnActiveOwnRuleReplaces(t *testing.T) {
	t.Parallel()
	for status, want := range map[model.Status]struct {
		gone, said bool
	}{model.Proposed: {said: true}, model.Trial: {said: true}, model.Retired: {}, model.Active: {gone: true}} {
		own := model.Book{Rules: []model.Rule{{ID: "acme.errors.1", Own: true, Status: status, Replaces: &model.Replaces{Rule: "go.errors.1", Reason: "r"}}}}
		book, replaced := withOwn(model.Book{Rules: []model.Rule{{ID: "go.errors.1"}}}, own)
		if (len(replaced) == 1) != want.gone || (len(ownSkips(own.Rules)) == 1) != want.gone {
			t.Errorf("%s: %d replaced, %d skipped", status, len(replaced), len(ownSkips(own.Rules)))
		}
		said := listReplaced(model.ProjectCheck{}, nil, book.Rules).Exempt
		if (len(said) == 1) != want.said {
			t.Errorf("%s: check says %v", status, said)
		} else if want.said && (!strings.Contains(said[0], "go.errors.1") || !strings.Contains(said[0], "acme.errors.1") || !strings.Contains(said[0], "active")) {
			t.Errorf("%s: the line is %q", status, said[0])
		}
	}
}

// TestTheHoldsRecordNamesAReplacedRule: a rule an own rule replaces is named
// among those left out for good, for the whole project.
//
// Risk: the record shows one rule fewer and does not say which.
func TestTheHoldsRecordNamesAReplacedRule(t *testing.T) {
	t.Parallel()
	from := holdsFrom{
		mask:     func(s string) string { return s },
		replaced: []replacedRule{{rule: model.Rule{ID: "go.errors.1", Status: model.Active}, by: "acme.errors.1", reason: "r"}},
	}
	got := holdsRecord(project.Loaded{}, from)
	if got == nil || !slices.Contains(got.LeftOut, model.LeftOutRule{Rule: "go.errors.1", Path: "."}) {
		t.Errorf("the record is %+v", got)
	}
}

// TestAnOwnRuleWithAPathNotReadIsRefused: an own rule's glob is held as a
// rule's of a followed part is.
//
// Risk: the path matches no folder, the must rule holds nowhere and no line
// says so.
func TestAnOwnRuleWithAPathNotReadIsRefused(t *testing.T) {
	t.Parallel()
	b := ownComputed()
	b.Rules[0].Scope = &model.RuleScope{Paths: []string{"src/[a"}}
	rule, why := globsUnread(b, []string{"go"})
	if why == nil || rule != "acme.errors.1" {
		t.Errorf("%q: %v", rule, why)
	}
	l := project.Loaded{Own: "/repo/own", Pin: model.Pin{Name: "acme"}}
	if got := holderOf(l, rule); got != ownFolder {
		t.Errorf("the fix is named in %s", got)
	}
}

// TestAnOwnRuleThatNamesACheckerIsRefused: gragas runs no code from the own
// folder, so an own rule that holds may not name a checker; a draft and a
// retired rule build nothing.
//
// Risk: the project believes its own check runs, while other code does.
func TestAnOwnRuleThatNamesACheckerIsRefused(t *testing.T) {
	t.Parallel()
	for status, refused := range map[model.Status]bool{model.Active: true, model.Trial: true, model.Proposed: false, model.Retired: false} {
		own := []model.Rule{{ID: "acme.errors.1", Status: status, Bindings: []model.Binding{{Tool: "standin", Checker: "mycheck"}}}}
		err := ownFaults(own, "acme", model.Book{})
		switch {
		case refused != (err != nil):
			t.Errorf("%s: %v", status, err)
		case refused && (!strings.Contains(err.Error(), "acme.errors.1") || !strings.Contains(err.Error(), "mycheck")):
			t.Errorf("%s: the refusal names neither: %v", status, err)
		}
	}
}
