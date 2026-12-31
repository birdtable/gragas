package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckNamesTheFieldALineLacks: a skip, change or level line without a
// field that is asked for is a finding at that line, naming the field and who
// asks; a passed review_by is one where it is asked for, and else is listed.
//
// Risk: a line passes because it is a level or a change, not a skip; or a
// passed day nobody asked for fails a project.
func TestCheckNamesTheFieldALineLacks(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1"}}}
	l := project.Loaded{PinPath: ".gragas/pin.json", Pin: model.Pin{
		Require: []string{"owner"},
		Skips:   []model.Skip{{Rule: "go.a.1", Line: 2, ReviewBy: "2026-01-01"}},
		Changes: []model.PinChange{{Rule: "go.a.1", Line: 3, Owner: "o"}},
		Levels:  []model.PinLevel{{For: "all", Is: model.LoudReport, Line: 4}},
	}}
	said := func(out model.ProjectCheck) []string {
		got := []string{}
		for _, f := range out.Findings {
			got = append(got, f.Msg)
			if f.Kind != model.GateRequiredField || f.File != ".gragas/pin.json" {
				t.Errorf("a finding of kind %q in %q", f.Kind, f.File)
			}
		}
		return got
	}
	passed := "skip of go.a.1: its review_by 2026-01-01 has passed"
	got := requiredChecks(l, book, "2027-01-01", model.ProjectCheck{})
	want := []string{
		"skip of go.a.1 holds no owner, which the project asks for",
		"level of all holds no owner, which the project asks for",
	}
	if !slices.Equal(said(got), want) || !slices.Equal(got.Exempt, []string{passed}) {
		t.Errorf("check says %q and lists %q, want %q", said(got), got.Exempt, want)
	}
	l.Pin.Require = []string{"review_by"}
	got = requiredChecks(l, book, "2027-01-01", model.ProjectCheck{})
	want = []string{
		passed + ", and the project asks for review_by",
		"change of go.a.1 holds no review_by, which the project asks for",
		"level of all holds no review_by, which the project asks for",
	}
	if !slices.Equal(said(got), want) || len(got.Exempt) != 0 {
		t.Errorf("check says %q and lists %q, want %q", said(got), got.Exempt, want)
	}
	got = requiredChecks(l, book, "", model.ProjectCheck{})
	if len(got.Findings) != 2 || len(got.NotChecked) != 1 {
		t.Errorf("with no date: %q, %+v", said(got), got.NotChecked)
	}
	// a line of a part is asked by the rulebook for the rules of that part
	l.Pin = model.Pin{Rulebook: "acme", Skips: []model.Skip{{Tag: "part:go", Line: 2}}}
	book.Identity.Require = []string{"approved_by"}
	got = requiredChecks(l, book, "2027-01-01", model.ProjectCheck{})
	want = []string{"skip of part:go holds no approved_by, which the rulebook acme asks for"}
	if !slices.Equal(said(got), want) {
		t.Errorf("a line of a part: %q, want %q", said(got), want)
	}
}

// TestAKeptLineWithoutAnAskedFieldIsNotAdded: keeping a weaker line adds no
// skip that lacks a field that is asked for, and shows the line with the
// listed name masked.
//
// Risk: init or upgrade writes a skip the next check fails.
func TestAKeptLineWithoutAnAskedFieldIsNotAdded(t *testing.T) {
	t.Parallel()
	say := func(s string) string {
		if s == "secretname" {
			return "<name>"
		}
		return s
	}
	c := &Change{question: &keeping{say: say, today: "2027-01-01"}}
	line := OpenLine{line: project.WeakLine{Rules: []model.RuleID{"go.a.1"}},
		asking: project.AskingOf(model.Pin{Require: []string{"approved_by"}}, model.Book{})}
	err := c.Keep(line, "", "secretname", "")
	const says = "a skip of go.a.1 needs approved_by, which the project asks for: "
	if err == nil || !strings.HasPrefix(err.Error(), says) || !strings.Contains(err.Error(), `"reason": "<name>"`) || len(c.question.added) != 0 {
		t.Errorf("keep: %v, added %+v", err, c.question.added)
	}
}
