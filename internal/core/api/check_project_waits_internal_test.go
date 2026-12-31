package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckListsTheRulesThatWait: each rule that waits is listed with what is in
// force and what waits and fails nothing, one that has waited more than 90 days
// ahead of the others.
// Risk: a rule waits for good, as nobody is told of it.
func TestCheckListsTheRulesThatWait(t *testing.T) {
	t.Parallel()
	ten := model.LockSetting{Severity: model.SeverityError, Value: 10}
	nine := model.LockSetting{Severity: model.SeverityError, Value: 9}
	waits := []model.LockWait{
		{Rule: "std.a.1", Tool: "standin", Key: "max", Since: "2026-10-02", Held: &ten, Waiting: nine},
		{Rule: "std.b.1", Tool: "standin", Key: "max", Since: "2026-10-01", Waiting: nine},
	}
	got := waitsSaid(waits, "2026-12-31")
	want := []string{
		"waits more than 90 days, since 2026-10-01, new: std.b.1 (standin max) waits; the release holds it at error 9",
		"waits since 2026-10-02, stricter: std.a.1 (standin max) stays at error 10; error 9 waits",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the rules that wait are said as %q", got)
	}
	if got := waitsSaid(waits, ""); len(got) != 2 || got[0][:11] != "waits since" {
		t.Errorf("with no day known, they are said as %q", got)
	}
}

// TestARowWrittenAfterARaiseIsNoHandEdit: after a raise and an upgrade in one
// branch, a row holds what the merge base's release has, since a later day.
// Risk: a correct project is red.
func TestARowWrittenAfterARaiseIsNoHandEdit(t *testing.T) {
	t.Parallel()
	at := func(v int64) *model.LockSetting { return &model.LockSetting{Severity: model.SeverityError, Value: v} }
	row := func(held int64, since string) model.LockWait {
		return model.LockWait{Rule: "go.a.1", Tool: "lint", Target: "source", Key: "max", Held: at(held), Since: since}
	}
	base := rowsByEntry([]model.LockWait{row(10, "2026-01-01")})
	before := map[project.WaitEntry]model.LockSetting{waitEntryOf(row(9, "")): *at(9)}
	for name, c := range map[string]struct {
		now   model.LockWait
		found int
	}{
		"what the base's release has, later": {row(9, "2026-02-01"), 0},
		"the base's held value, later":       {row(10, "2026-02-01"), 1},
		"a third value":                      {row(11, "2026-02-01"), 1},
	} {
		if got := waitsOver("lock", base, []readSettings{{set: before}}, []model.LockWait{c.now}); len(got) != c.found {
			t.Errorf("%s: findings %+v, want %d", name, got, c.found)
		}
	}
}

// TestAKeyMoreOfARuleNewAtTheBase: the merge base has a rule new at one key,
// and today's lock has a row of a key more. It holds nothing beside a row that
// holds nothing, and off where a raise left no such row. Risk: check is red
// after a raise, or takes a hand's off beside a rule that waits.
func TestAKeyMoreOfARuleNewAtTheBase(t *testing.T) {
	t.Parallel()
	off := &model.LockSetting{Severity: model.SeverityOff}
	row := func(key string, held *model.LockSetting) model.LockWait {
		return model.LockWait{Rule: "go.a.1", Tool: "lint", Target: "source", Key: key, Held: held}
	}
	base := rowsByEntry([]model.LockWait{row("a", nil)})
	before := map[project.WaitEntry]model.LockSetting{waitEntryOf(row("a", nil)): {Severity: model.SeverityError}}
	for name, c := range map[string]struct {
		now   []model.LockWait
		found int
	}{
		"raised, the new key off":     {[]model.LockWait{row("b", off)}, 0},
		"waits, the new key nothing":  {[]model.LockWait{row("a", nil), row("b", nil)}, 0},
		"waits, the new key off":      {[]model.LockWait{row("a", nil), row("b", off)}, 1},
		"raised, the new key nothing": {[]model.LockWait{row("b", nil)}, 0},
	} {
		if got := waitsOver("lock", base, []readSettings{{set: before}}, c.now); len(got) != c.found {
			t.Errorf("%s: findings %+v, want %d", name, got, c.found)
		}
	}
}

// TestTheMarksOfARowAreTheMergeBases: a row says looser or changed as the merge
// base's row of the same release does. Risk: a mark written by hand leaves the
// stricter value out of the second file.
func TestTheMarksOfARowAreTheMergeBases(t *testing.T) {
	t.Parallel()
	row := model.LockWait{Rule: "go.a.1", Tool: "lint", Target: "source", Key: "max", Since: "2026-01-01"}
	for name, change := range map[string]func(w *model.LockWait){
		"looser":  func(w *model.LockWait) { w.Looser = true },
		"changed": func(w *model.LockWait) { w.Changed = true },
	} {
		now := row
		change(&now)
		if got := waitsAtBase("lock", []model.LockWait{row}, []model.LockWait{now}, nil); len(got) != 1 {
			t.Errorf("%s: findings %+v, want one", name, got)
		}
		if got := waitsAtBase("lock", []model.LockWait{now}, []model.LockWait{now}, nil); len(got) != 0 {
			t.Errorf("%s, as the base has it: findings %+v", name, got)
		}
	}
}

// TestScopedByKeepsWhatAManifestNarrows: a package a manifest narrows keeps
// its parts and kinds under another pin's scope and takes its tags; any other
// takes the scope whole. Risk: a package is judged by the merge base's pin
// under a part its manifest leaves out.
func TestScopedByKeepsWhatAManifestNarrows(t *testing.T) {
	t.Parallel()
	pin := project.ScopeFrom([]string{"part:base", "part:std", "lang:go"})
	got := scopedBy([]unit{
		{scope: project.Scope{Parts: []string{"old"}}},
		{scope: project.Scope{Manifest: "a/.gragas/manifest.json", Parts: []string{"base"}, Tags: []string{"lang:ts"}}},
	}, pin)
	if !slices.Equal(got[0].scope.Parts, pin.Parts) || !slices.Equal(got[0].scope.Tags, pin.Tags) {
		t.Errorf("no manifest: %+v", got[0].scope)
	}
	if !slices.Equal(got[1].scope.Parts, []string{"base"}) || !slices.Equal(got[1].scope.Tags, pin.Tags) {
		t.Errorf("a manifest: %+v", got[1].scope)
	}
}

// TestWhatTheMergeBasesReleaseLeavesOut: a line that names a rule, of take or
// of skip, leaves nothing out of the merge base's release where the rule stands
// under another id now and is followed there. A line of a subject stays. Risk:
// check refuses the row an upgrade wrote, or takes a rule switched off by hand.
func TestWhatTheMergeBasesReleaseLeavesOut(t *testing.T) {
	t.Parallel()
	wraps := []model.RuleTag{{Dimension: model.SubjectDimension, Tag: "subject.wraps"}}
	book := model.Book{Rules: []model.Rule{{ID: "go.taken-anew"}, {ID: "go.never"}, {ID: "go.skipped-anew"}, {ID: "go.wrapped", Tags: wraps}}}
	renamed := map[model.RuleID][]model.RuleID{"go.taken-anew": {"go.new"}, "go.skipped-anew": {"go.other"}, "go.wrapped": {"go.plain"}}
	is := []model.Rule{{ID: "go.new", Aliases: []model.RuleID{"go.taken-anew"}}, {ID: "go.other", Aliases: []model.RuleID{"go.skipped-anew"}}, {ID: "go.plain"}}
	for name, c := range map[string]struct {
		pin  model.Pin
		want []string
	}{
		"a take":  {model.Pin{Take: []model.Take{{Rule: "go.taken-anew"}, {Rule: "go.skipped-anew"}, {Rule: "go.wrapped"}}}, []string{"go.never"}},
		"a skip":  {model.Pin{Skips: []model.Skip{{Rule: "go.skipped-anew", Reason: "r"}, {Rule: "go.never", Reason: "r"}}}, []string{"go.never"}},
		"subject": {model.Pin{Skips: []model.Skip{{Subject: "wraps", Reason: "r"}}}, []string{"go.wrapped"}},
	} {
		check := placedCheck{l: project.Loaded{Pin: c.pin}}
		var got []string
		for _, l := range check.baseLeftOut(book, c.pin.Take, renamed, is, func(model.RuleID) bool { return true }) {
			got = append(got, l.Rule)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: left out of the base's release: %q, want %q", name, got, c.want)
		}
	}
}
