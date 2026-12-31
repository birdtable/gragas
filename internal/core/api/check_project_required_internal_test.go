package coreapi

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestEachRequiredRuleIsCountedUnderItsCause: a project with one required rule
// of each cause shows each in its own number, and a rule that is not required
// or is on trial in none. Risk: status says a rule can fail a project that
// only warns, or that nothing has proven to find anything.
func TestEachRequiredRuleIsCountedUnderItsCause(t *testing.T) {
	t.Parallel()
	bound := func(tool string) model.Binding {
		return model.Binding{Tool: tool, Key: "k", Severity: model.SeverityError}
	}
	rule := func(id model.RuleID, bindings ...model.Binding) model.Rule {
		return model.Rule{ID: id, Strength: model.Must, Status: model.Active, Bindings: bindings}
	}
	warns := bound("lint")
	warns.Severity = model.SeverityWarning
	half := bound("lint")
	half.Key, half.Misses = "half", "some of it"
	of := func(tool, key string) model.Binding {
		b := bound(tool)
		b.Key = key
		return b
	}
	computed := of(audit.Program, audit.KeyLink)
	computedWarns := computed
	computedWarns.Severity = model.SeverityWarning
	should := rule("x.a.20", bound("lint"))
	should.Strength = model.Should
	trial := rule("x.a.21", bound("lint"))
	trial.Status = model.Trial
	book := model.Book{Rules: []model.Rule{
		rule("x.a.1", of("lint", "held")), rule("x.a.2", half),
		rule("x.a.3"), rule("x.a.4", warns), rule("x.a.5", of("gone", "k")), rule("x.a.6", of("lint", "unproven")),
		rule("x.a.7", model.Binding{Rung: model.MaxRung}), rule("x.a.16", model.Binding{Rung: model.MaxRung, NoTool: "only a person can say"}), rule("x.a.8", of("lint", "weak")), rule("x.a.9", of("lint", "waived")),
		rule("x.a.10", of("lint", "unread")), should, trial,
		// its own check is named and not there
		rule("x.a.11", of("lint", "own")),
		// held by the second binding alone, which nothing proves
		rule("x.a.12", of("lint", "weak"), of("lint", "unproven")),
		rule("x.a.13", warns, of("lint", "weak")), rule("x.a.14", of("gone", "k"), of("lint", "weak")),
		rule("x.a.15", warns, of("lint", "unproven")),
		// a check gragas computes is proven by gragas's own tests; a recorded run is not
		rule("x.a.17", computed), rule("x.a.18", computedWarns), rule("x.a.19", of(audit.Program, "record-tests")),
	}}
	judged := []audit.Judged{
		{Rule: "x.a.1", Tool: "lint", Key: "held"}, {Rule: "x.a.2", Tool: "lint", Key: "half"},
		{Rule: "x.a.4", Tool: "lint", Key: "k"}, {Rule: "x.a.6", Tool: "lint", Key: "unproven"},
		{Rule: "x.a.8", Tool: "lint", Key: "weak", Why: "its tool config does not hold it"},
		{Rule: "x.a.9", Tool: "lint", Key: "waived", Why: "waived until 2027-01-01"},
		{Rule: "x.a.12", Tool: "lint", Key: "weak", Why: "its tool config does not hold it"}, {Rule: "x.a.12", Tool: "lint", Key: "unproven"},
		{Rule: "x.a.13", Tool: "lint", Key: "k"}, {Rule: "x.a.13", Tool: "lint", Key: "weak", Why: "its tool config does not hold it"},
		{Rule: "x.a.14", Tool: "lint", Key: "weak", Why: "its tool config does not hold it"},
		{Rule: "x.a.15", Tool: "lint", Key: "k"}, {Rule: "x.a.15", Tool: "lint", Key: "unproven"},
		{Rule: "x.a.20", Tool: "lint", Key: "k"}, {Rule: "x.a.21", Tool: "lint", Key: "k"},
	}
	for i, why := range []string{whyOff, whyWeaker, whyDiffers, whyAbsent, whyOn} {
		id := model.RuleID("x.b." + strconv.Itoa(i+1))
		book.Rules = append(book.Rules, rule(id, of("lint", "k")))
		judged = append(judged, audit.Judged{Rule: string(id), Tool: "lint", Key: "k", Why: why})
	}
	proven := model.Grid{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if b.Key != "unproven" && b.Tool != audit.Program {
				proven[b.Ref(r.ID)] = model.TruthPass
			}
		}
	}
	from := holdsFrom{
		book: book, judged: judged, units: []unit{{scope: project.Scope{Parts: []string{"x"}}}},
		proven: proven, recorded: []model.RecordedRow{{Rule: "x.a.19", Asked: true, State: model.RecordedIsShown}}, held: []model.HeldRow{{Rule: "x.a.11", State: model.HeldIsMissing}}, noPlugin: func(tool string) bool { return tool == "gone" },
		mask: func(s string) string { return s },
	}
	got := holdsRecord(project.Loaded{}, from)
	want := model.RequiredHolds{CanFail: 3, NoCheck: 1, OnlyWarns: 2, NoPlugin: 1, NotProven: 3, Reader: 2, NotHeld: 10, Waived: 1, NotCompared: 1, ReaderBy: &model.ReaderSplit{NoTool: 1, NoCheckYet: 1}}
	if got == nil || got.Required == nil || !reflect.DeepEqual(*got.Required, want) {
		t.Fatalf("Required = %+v, want %+v", got.Required, want)
	}
	if n := got.Held + got.Half + got.Reader + len(got.Open); n != len(book.Rules) {
		t.Errorf("the four counts add up to %d of %d rules", n, len(book.Rules))
	}
	if want := (model.ReaderSplit{NoTool: 1, NoCheckYet: 1}); got.ReaderBy == nil || *got.ReaderBy != want {
		t.Errorf("ReaderBy = %+v, want %+v", got.ReaderBy, want)
	}
	from.proven = nil
	if got := holdsRecord(project.Loaded{}, from); got.Required != nil {
		t.Errorf("with the proofs not read, Required = %+v; want none", got.Required)
	}
}
