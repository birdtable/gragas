package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// statusOf is a project pinned to release 1.2.0 of example for the go part
// and the service kind, with one rule of go, one of web, and one of go that
// an exemption by kind leaves out.
func statusOf() project.StatusInput {
	book := model.Book{Rules: []model.Rule{
		{ID: "go.errors.1", Statement: "Wrap the error."},
		{ID: "web.a11y.1", Statement: "Label the field."},
		{ID: "go.errors.2", Statement: "Name the cause.", Exemptions: []model.Exemption{{Kinds: []string{"service"}, Reason: "logged"}}},
	}}
	book.Identity.Tested = &model.Tested{Tools: []model.Version{{Name: "golangci-lint", Version: "2.1.0"}}}
	return project.StatusInput{
		Loaded: project.Loaded{PinPath: ".gragas/pin.yaml",
			Pin: model.Pin{Rulebook: "example", Version: "1.2.0", Parts: []string{"go"}, Kinds: []string{"service"}}},
		Book: book,
		Held: []model.Held{
			{Rule: "go.errors.1", Standing: model.StandingEnforced},
			{Rule: "web.a11y.1", Standing: model.StandingEnforced},
			{Rule: "go.errors.2", Standing: model.StandingEnforced},
		},
		Engine:       "1.0.0",
		WithdrawnWhy: "no fetch is recorded",
	}
}

// TestStatusListsTheRulesOfThePinsPartsAndKindsOnly: a rule of another part
// and one exempt by the project's kind are not listed. Risk: a status that
// lists every rule of the book.
func TestStatusListsTheRulesOfThePinsPartsAndKindsOnly(t *testing.T) {
	t.Parallel()
	got := project.Status(statusOf())
	if len(got.Groups) != 1 || len(got.Groups[0].Rules) != 1 || got.Groups[0].Rules[0].ID != "go.errors.1" {
		t.Fatalf("groups %+v, want go.errors.1 alone", got.Groups)
	}
}

// TestStatusOfAReleaseAlwaysSaysWithdrawnIsNotChecked: the withdrawn row is
// there for a release even when the state file lists nothing withdrawn, and
// no withdrawn warning is raised on the state file's word. Risk: a committed
// state file taken for the release's standing.
func TestStatusOfAReleaseAlwaysSaysWithdrawnIsNotChecked(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.State = model.ProjectState{LastFetch: "2026-12-01", Withdrawn: []string{"1.2.0"}}
	in.WithdrawnWhy = "the list is not read"
	got := project.Status(in)
	if !slices.Contains(got.NotChecked, project.NotCheckedWithdrawn+": the list is not read") {
		t.Fatalf("not checked %q lacks the withdrawn row", got.NotChecked)
	}
	if slices.ContainsFunc(got.Warnings, func(w model.StatusWarning) bool { return w.Kind == model.WarnWithdrawn }) {
		t.Fatalf("warnings %+v hold a withdrawn warning on the state file's word", got.Warnings)
	}
	if got.LastFetch.Value == nil || *got.LastFetch.Value != "2026-12-01" {
		t.Fatalf("last fetch %+v", got.LastFetch)
	}
}

// TestStatusOfAFolderPinHasNoReleaseRows: a pin of a folder has a null
// release with why, and no withdrawn or archived row. Risk: rows about a
// release that is not there.
func TestStatusOfAFolderPinHasNoReleaseRows(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.Loaded.Pin.Version = ""
	got := project.Status(in)
	if got.Release.Value != nil || got.Release.Reason == "" {
		t.Fatalf("release %+v, want null with why", got.Release)
	}
	if len(got.NotChecked) != 0 {
		t.Fatalf("not checked %q, want none", got.NotChecked)
	}
}

// TestStatusWarnsOfALockBehindAnArchivedBookAndAnOldEngine: each warning
// names what it is about. Risk: a warning lost, or one of the wrong kind.
func TestStatusWarnsOfALockBehindAnArchivedBookAndAnOldEngine(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.Loaded.Records.Lock = &model.ProjectLock{Release: model.LockRelease{Version: "1.1.0"}}
	in.Book.Identity.Kind = model.KindArchived
	in.Book.Identity.Tested.MinEngine = "1.3.0"
	got := project.Status(in)
	want := map[model.StatusWarningKind]string{model.WarnLockMismatch: "is behind", model.WarnArchived: "archived", model.WarnEngine: "below"}
	for kind, says := range want {
		i := slices.IndexFunc(got.Warnings, func(w model.StatusWarning) bool { return w.Kind == kind })
		if i < 0 || !strings.Contains(got.Warnings[i].Msg, says) {
			t.Errorf("warnings %+v: no %s warning saying %q", got.Warnings, kind, says)
		}
	}
	if slices.ContainsFunc(got.NotChecked, func(s string) bool { return strings.HasPrefix(s, project.NotCheckedArchived) }) {
		t.Errorf("not checked %q says archived is not checked of an archived book", got.NotChecked)
	}
}

// TestStatusHoldsEachFoundToolToTheTestedSet: a tool found at a version of
// the tested set is in it, one found at another is not, and one not found
// is null with why. Risk: an in_tested_set given for a tool not found.
func TestStatusHoldsEachFoundToolToTheTestedSet(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.State.Tools = []model.StateTool{{Name: "golangci-lint", Version: "2.0.0"}, {Name: "task", Version: "3.40.0"}}
	got := project.Status(in)
	if len(got.Tools) != 2 {
		t.Fatalf("tools %+v, want two", got.Tools)
	}
	for _, r := range got.Tools {
		if r.InTested == nil || *r.InTested {
			t.Errorf("%s: in tested set %v, want false", r.Name, r.InTested)
		}
	}
	in.State.Tools = nil
	in.Unread = errors.New("state.yaml:1: not YAML")
	got = project.Status(in)
	if got.Tools[0].Found.Value != nil || got.Tools[0].InTested != nil || got.Tools[0].Found.Reason != "state.yaml:1: not YAML" {
		t.Fatalf("tool %+v, want null found with the read's reason", got.Tools[0])
	}
}
