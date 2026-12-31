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
	l := project.Loaded{Records: project.Records{Lock: &model.LockRecord{Waits: []model.LockWait{
		{Rule: "std.a.1", Tool: "standin", Key: "max", Since: "2026-10-02", Held: &ten, Waiting: nine},
		{Rule: "std.b.1", Tool: "standin", Key: "max", Since: "2026-10-01", Waiting: nine},
	}}}}
	got := waitChecks(l, "2026-12-31", model.ProjectCheck{})
	want := []string{
		"waits more than 90 days, since 2026-10-01, new: std.b.1 (standin max) waits; the release holds it at error 9",
		"waits since 2026-10-02, stricter: std.a.1 (standin max) stays at error 10; error 9 waits",
	}
	if !slices.Equal(got.Exempt, want) || len(got.Findings) != 0 {
		t.Errorf("the rules that wait are said as %q, with %d findings", got.Exempt, len(got.Findings))
	}
	if got := waitChecks(l, "", model.ProjectCheck{}); len(got.Exempt) != 2 || got.Exempt[0][:11] != "waits since" {
		t.Errorf("with no day known, they are said as %q", got.Exempt)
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
		if got := waitsOver("lock", base, before, []model.LockWait{c.now}); len(got) != c.found {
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
		if got := waitsAtBase("lock", []model.LockWait{row}, []model.LockWait{now}); len(got) != 1 {
			t.Errorf("%s: findings %+v, want one", name, got)
		}
		if got := waitsAtBase("lock", []model.LockWait{now}, []model.LockWait{now}); len(got) != 0 {
			t.Errorf("%s, as the base has it: findings %+v", name, got)
		}
	}
}
