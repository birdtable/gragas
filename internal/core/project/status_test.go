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
		Loaded: project.Loaded{PinPath: ".gragas/pin.json",
			Pin: model.Pin{Rulebook: "example", Version: "1.2.0", Tags: []string{"part:go", "kind:service"}}},
		Book: book,
		Held: []model.Held{
			{Rule: "go.errors.1", Standing: model.StandingEnforced},
			{Rule: "web.a11y.1", Standing: model.StandingEnforced},
			{Rule: "go.errors.2", Standing: model.StandingEnforced},
		},
		Engine:        "1.0.0",
		WithdrawnRows: []string{project.NotCheckedWithdrawn + ": no fetch is recorded"},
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

// TestStatusOfAReleaseSaysWithdrawnIsNotCheckedWhenNoListSpoke: the row is
// there for a release whose list was not read, and a state file that lists
// the release is not taken for the release's standing, since the reader gave
// no list. Risk: a committed state file taken for the release's standing.
func TestStatusOfAReleaseSaysWithdrawnIsNotCheckedWhenNoListSpoke(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.State = model.ProjectState{LastFetch: "2026-12-01", Withdrawn: []model.WithdrawnList{{Source: "s", Read: "2026-12-01", Releases: []string{"1.2.0"}}}}
	in.WithdrawnRows = []string{project.NotCheckedWithdrawn + ": the list is not read"}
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

// TestStatusWarnsOfAReleaseTheListThatSpokeWithdraws: a list that speaks and
// names the pin's release is a withdrawn warning that says how the list
// speaks and no not-checked row; one that does not name it is neither.
// Risk: a withdrawn release listed as clean, or a clean one warned of.
func TestStatusWarnsOfAReleaseTheListThatSpokeWithdraws(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.WithdrawnRows = nil
	in.Withdrawn, in.WithdrawnAsOf = []string{"1.1.0", "1.2.0"}, "as the list read on 2026-12-01 says"
	got := project.Status(in)
	i := slices.IndexFunc(got.Warnings, func(w model.StatusWarning) bool { return w.Kind == model.WarnWithdrawn })
	if i < 0 || got.Warnings[i].Msg != "release 1.2.0 is withdrawn, as the list read on 2026-12-01 says" {
		t.Fatalf("warnings %+v, want the withdrawn warning with how the list speaks", got.Warnings)
	}
	if slices.ContainsFunc(got.NotChecked, func(s string) bool { return strings.HasPrefix(s, project.NotCheckedWithdrawn) }) {
		t.Fatalf("not checked %q holds a withdrawn row of a list that spoke", got.NotChecked)
	}
	in.Withdrawn = []string{"1.1.0"}
	if got := project.Status(in); len(got.Warnings) != 0 {
		t.Fatalf("warnings %+v, want none of a release the list does not name", got.Warnings)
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
	in.Loaded.Records.Lock = &model.LockRecord{Version: "1.1.0"}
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

// TestStatusAndCheckAgreeOnAScopeByKindWhereNoKindIsDeclared: a project that
// declares no kind lists the rule a scope by kind narrows, as check judges it
// there, and an exemption by kind lifts nothing from it. Risk: status shows
// fewer rules than check judges.
func TestStatusAndCheckAgreeOnAScopeByKindWhereNoKindIsDeclared(t *testing.T) {
	t.Parallel()
	in := statusOf()
	in.Loaded.Pin.Tags = []string{"part:go"}
	in.Book.Rules[0].Scope = &model.RuleScope{Kinds: []string{"service"}}
	var listed []model.RuleID
	for _, g := range project.Status(in).Groups {
		for _, r := range g.Rules {
			listed = append(listed, r.ID)
		}
	}
	var judged []model.RuleID
	folder := project.Scope{Parts: []string{"go"}}
	for _, r := range in.Book.Rules {
		if folder.Applies(r, "", nil).Verdict == project.InScope {
			judged = append(judged, r.ID)
		}
	}
	want := []model.RuleID{"go.errors.1", "go.errors.2"}
	if !slices.Equal(listed, want) || !slices.Equal(judged, want) {
		t.Fatalf("status lists %v and check judges %v, want %v for both", listed, judged, want)
	}
}
