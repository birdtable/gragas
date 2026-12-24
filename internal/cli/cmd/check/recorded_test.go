package check_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// recordedRows is a rule a run shows, one with no run, and one whose run is refused.
func recordedRows() []model.RecordedRow {
	return []model.RecordedRow{
		{Rule: "go.errors.1", Run: "first", Asked: true, State: model.RecordedIsShown, Own: []string{`the tool's version, version "1.0.0"`, "no copy-press was recorded"}},
		{Rule: "go.errors.2", Asked: true, State: model.RecordedIsNotChecked, Why: []string{"no record"}},
		{Rule: "go.errors.3", Run: "other", State: model.RecordedIsRefused},
	}
}

// TestTheRecordedRunsAreListed: each run with its rule, its state and what was taken on its own word, and the count of
// the rules that none shows, in the closing line and under --json.
//
// Risk: a rule shown on a run's own word, with nobody told of it.
func TestTheRecordedRunsAreListed(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{Recorded: recordedRows()})
	runCheck(t, s)
	want := []model.Block{model.Heading{Text: "Recorded runs"}, model.List{Items: []string{
		`go.errors.1: run "first", nothing found; on its own word: the tool's version, version "1.0.0"; no copy-press was recorded`,
		`go.errors.3: run "other", refused`,
	}}}
	if got := s.ended.Lead; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !strings.Contains(s.ended.What, "1 rule with no recorded run that shows it") {
		t.Errorf("the count is not said: %q", s.ended.What)
	}

	s = inProject(model.ProjectCheck{Recorded: recordedRows()[1:2]})
	runCheck(t, s)
	if len(s.ended.Lead) != 0 {
		t.Errorf("a rule with no run: got %+v, want no block", s.ended.Lead)
	}

	s = inProject(model.ProjectCheck{Recorded: recordedRows()})
	s.json = true
	runCheck(t, s)
	got, ok := (*s.written).(coreapi.ProjectDoc)
	if !ok || got.RecordedNotChecked != 1 || !reflect.DeepEqual(got.Recorded, recordedRows()) {
		t.Errorf("the document is %+v", *s.written)
	}
}

// TestTheRunPointIsOneOfTheClosedSet: the flag's run point reaches the check, and a word that is none ends the run.
//
// Risk: a mistyped point in a CI line, under which no rule is ever held.
func TestTheRunPointIsOneOfTheClosedSet(t *testing.T) {
	t.Parallel()
	for _, at := range append([]model.RunPoint{""}, model.RunPoints()...) {
		s := inProject(model.ProjectCheck{})
		var args []string
		if at != "" {
			args = []string{"--run-point", string(at)}
		}
		runCheck(t, s, args...)
		if !*s.projectAsked || *s.point != at {
			t.Errorf("%q: the check was asked %t, at %q", at, *s.projectAsked, *s.point)
		}
	}
	for _, args := range [][]string{{"--run-point", "landing"}, {"--run-point="}} {
		s := inProject(model.ProjectCheck{})
		runCheck(t, s, args...)
		if *s.projectAsked || s.ended.Word != model.Usage || !strings.Contains(s.ended.What, "the run points are edit, ") {
			t.Errorf("%s: asked %t, ended %+v", slices.Concat(args), *s.projectAsked, *s.ended)
		}
	}
}
