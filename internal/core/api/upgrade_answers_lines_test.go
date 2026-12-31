package coreapi_test

// One run that answers two rulebooks and moves a line of change writes both:
// the answer takes a line out and adds one, and each edit still reaches the
// line it was made for.

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// twoSettings gives the second rule of book two settings of its own.
func twoSettings(book *model.Book, errcheck int) {
	one := book.Rules[0].Bindings[0]
	two := []model.Binding{one, one}
	two[0].Key, two[0].Value = "errcheck", int64(errcheck)
	two[1].Key, two[1].Value = "revive", int64(30)
	book.Rules[1].Bindings = two
}

// answeredBefore is a project of two rulebooks whose pin holds a line that
// answers their setting, and after it a line of each of keys over the first
// rulebook's second rule; with it the first rulebook as its release holds it.
func answeredBefore(t *testing.T, keys ...string) (severalProject, model.Book) {
	t.Helper()
	s := setUpSeveralOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) { twoSettings(b, 10) })
	// the first rulebook takes the two settings in a release of its own
	first := followedBook(t)
	twoSettings(&first, 10)
	s.releases(t, bookFrom, "1.1.0", first)
	if _, why := s.answeredIn(t, "fixture-parent", "lift", nil); why != "" {
		t.Fatal(why)
	}
	s.apart(t, "1.1.0")
	if _, why := s.answered(t, "first", &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "fixture-parent", Rule: "std.errors.4"}}}); why != "" {
		t.Fatal(why)
	}
	lines := s.parsed(t, s.files(t)[0]).Changes
	for _, key := range keys {
		lines = append(lines, model.PinChange{Rule: "std.errors.2", Tool: "golangci-lint", Key: key, Value: 5, Reason: "ours"})
	}
	s.holds(t, "change", lines, nil)
	return s, first
}

// answeredAgain upgrades the first rulebook to release 1.2.0, which holds next,
// and answers the setting for the other rulebook this time.
func (s severalProject) answeredAgain(t *testing.T, next model.Book) []model.PinChange {
	t.Helper()
	s.releases(t, bookFrom, "1.2.0", next)
	if _, why := s.answeredIn(t, "fixture-parent", "again", &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: "std.errors.4", Reason: "ours"}}}); why != "" {
		t.Fatal(why)
	}
	return s.parsed(t, s.files(t)[0]).Changes
}

// TestAnAnswerLeavesEachEditOnItsOwnLine: with two lines of one rule after the
// answered one, was is written on the line whose value the release moved.
// Risk: the other setting's line takes it, and nothing is said.
func TestAnAnswerLeavesEachEditOnItsOwnLine(t *testing.T) {
	t.Parallel()
	s, next := answeredBefore(t, "errcheck", "revive")
	twoSettings(&next, 20)
	got := s.answeredAgain(t, next)
	if len(got) != 3 || got[0].Key != "errcheck" || got[0].Was == nil || got[1].Key != "revive" || got[1].Was != nil || got[2].Rule != "std.errors.4" {
		t.Errorf("the pin holds %+v", got)
	}
}

// TestASwitchWritesTheAnswerAndTheMovedLine: a switch that answers a setting
// of the rulebook that arrives writes the answer, and the line of the rule
// that moves to it names it under its new name. Risk: the pin keeps its lines as they were and the answer is lost.
func TestASwitchWritesTheAnswerAndTheMovedLine(t *testing.T) {
	t.Parallel()
	third := secondBook(t)
	third.Identity.Name = "third"
	twoSettings(&third, 10)
	third.Rules[3].Bindings = slices.Clone(third.Rules[3].Bindings)
	third.Rules[3].Bindings[0].Value = false
	second := secondBook(t)
	twoSettings(&second, 10)
	s := setUpSeveralOf(t, mappedToThird(second), func(b *model.Book) { twoSettings(b, 10) })
	s.holds(t, "change", []model.PinChange{{Rule: "second:std.errors.2", Tool: "golangci-lint", Key: "errcheck", Value: 5, Reason: "ours"}}, nil)
	s.books = &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "fixture-parent", Rule: "std.errors.4"}}}
	ch, r := s.switched(t, "second", third, nil)
	if r != nil {
		t.Fatalf("refused: %s", said(r))
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	got := s.parsed(t, s.files(t)[0]).Changes
	if len(got) != 2 || got[0].Rule != "third:std.errors.2" || got[1].Rule != "std.errors.4" || len(got[1].Over) != 2 {
		t.Errorf("the pin holds %+v", got)
	}
}

// TestAnAnswerAndAMovedLineAreBothWritten: a run that answers a setting anew
// and renames the rule another line of change is of writes that line under the
// new id, with the new answer. Risk: one edit of the pin overwrites the other,
// or the answer takes the line that moved.
func TestAnAnswerAndAMovedLineAreBothWritten(t *testing.T) {
	t.Parallel()
	s, next := answeredBefore(t, "errcheck")
	next.Rules[1].Aliases = []model.RuleID{next.Rules[1].ID}
	next.Rules[1].ID = "std.errors.22"
	got := s.answeredAgain(t, next)
	if len(got) != 2 || got[0].Rule != "std.errors.22" || got[0].Key != "errcheck" || got[1].Rule != "std.errors.4" || got[1].Value != false {
		t.Errorf("the pin holds %+v", got)
	}
}
