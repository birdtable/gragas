package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const unreadThird = "https://example.com/unread-third.git"

// waitingThree is a project of three rulebooks. Each of those at moves, in
// turn, to a release that binds its first rule to one more key, the one at
// apart saying the rule in other words, so that it shares it with none.
func waitingThree(t *testing.T, apart int, moves ...int) severalProject {
	t.Helper()
	s := boundSeveral(t)
	third := followedBook(t)
	third.Identity.Name = "third"
	limitedBook(&third)
	third.Rules[1].Statement += " Third."
	s.w.CommitTip(unreadThird, "withdrawn.json", jsonLine(noneOut))
	s.boundRelease(t, unreadThird, "1.0.0", third)
	s.repin(t, func(pin map[string]any) {
		pin["rulebooks"] = append(pin["rulebooks"].([]any), map[string]any{"name": "third", "source": unreadThird, "version": "1.0.0"})
	})
	s.moved(t, "")
	s.gain(t, third, apart, moves...)
	return s
}

// gain moves each rulebook at moves as waitingThree says, third being the
// third rulebook's book where the project lists one.
func (s severalProject) gain(t *testing.T, third model.Book, apart int, moves ...int) {
	t.Helper()
	first, second := followedBook(t), secondBook(t)
	limitedBook(&first)
	limitedBook(&second)
	ownKey(&second)
	books, froms := []model.Book{first, second, third}, []string{bookFrom, secondFrom, unreadThird}
	for _, at := range moves {
		book := books[at]
		book.Rules = slices.Clone(book.Rules)
		book.Rules[0].Bindings = []model.Binding{{Tool: "standin", Target: model.TargetSource, Key: "max-new", Value: int64(10), Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
		if at == apart {
			book.Rules[0].Statement += " Alone."
		}
		s.boundRelease(t, froms[at], "1.1.0", book)
		s.repin(t, func(pin map[string]any) { pin["rulebooks"].([]any)[at].(map[string]any)["version"] = "1.1.0" })
		s.moved(t, book.Identity.Name)
	}
}

// waiting are the ids of the rows that wait, sorted.
func (s severalProject) waiting(t *testing.T) string {
	t.Helper()
	var ids []string
	for _, w := range s.lock(t).Waits {
		ids = append(ids, string(w.Rule))
	}
	slices.Sort(ids)
	return strings.Join(ids, " ")
}

// TestAWaitingRowSharedWithALaterRulebookRefusesAnUnreadRemoval: a rule two of
// three rulebooks share has one row, under the first one's name. Where that one
// goes unread, the row is not told from a row of its own rule, whether it was
// the first of the pin or not. Risk: the other keeps the rule and what waited
// comes into force unasked.
func TestAWaitingRowSharedWithALaterRulebookRefusesAnUnreadRemoval(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		apart, gone int
		moves       []int
		rows, book  string
	}{
		// the first shares with the third, and the second has its own row
		"the first goes":   {1, 0, []int{2, 0, 1}, "second:std.errors.1 std.errors.1", "fixture-parent"},
		"a later one goes": {-1, 1, []int{2, 1}, "second:std.errors.1", "second"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := waitingThree(t, c.apart, c.moves...)
			if got := s.waiting(t); got != c.rows {
				t.Fatalf("the rows that wait are %q, want %q", got, c.rows)
			}
			s.gone(t, c.gone)
			s.refuses(t, func(a *coreapi.UpgradeAsk) { a.Unread = c.book }, "which the rulebook that could not be read may share")
		})
	}
}

// TestARulebookPutInFrontRefusesAnIDItWouldTakeOver: a rulebook added before
// the others writes its rules by the id alone, so what the project wrote for
// the old first one's rule would name the new one's. Added last, it takes none.
// Risk: an exemption or a skip passes over to a rule nobody wrote it for.
func TestARulebookPutInFrontRefusesAnIDItWouldTakeOver(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, text, says string }{
		"a comment":      {"main.go", "package main //nolint:a // std.errors.2\n", "the comment on line 1 of main.go names std.errors.2"},
		"an exemption":   {project.ExemptionsFile, `{"exemptions":[{"rule":"std.errors.2","reason":"r","owner":"o","expires":"2027-01-31"}]}`, "a row of " + project.ExemptionsFile + " names std.errors.2"},
		"a package take": {"svc/.gragas/pin.json", `{"format": 1, "take": [{"rule": "std.errors.2"}]}` + "\n", "of svc/.gragas/pin.json names std.errors.2"},
	} {
		for place, front := range map[string]bool{"in front": true, "last": false} {
			t.Run(name+", "+place, func(t *testing.T) {
				t.Parallel()
				s := boundSeveral(t)
				third := followedBook(t)
				third.Identity.Name = "third"
				limitedBook(&third)
				third.Rules[1].Statement += " Third."
				s.w.CommitTip(unreadThird, "withdrawn.json", jsonLine(noneOut))
				s.boundRelease(t, unreadThird, "1.0.0", third)
				s.repin(t, func(pin map[string]any) {
					entry := map[string]any{"name": "third", "source": unreadThird, "version": "1.0.0"}
					list := pin["rulebooks"].([]any)
					if front {
						list = slices.Insert(list, 0, any(entry))
					} else {
						list = append(list, entry)
					}
					if name == "a package take" {
						for _, e := range list {
							if e.(map[string]any)["name"] == "third" {
								continue
							}
							e.(map[string]any)["take"] = []any{map[string]any{"rule": "std.errors.3"}}
						}
					}
					pin["rulebooks"] = list
				})
				s.with(t, c.file, c.text)
				asked := func(a *coreapi.UpgradeAsk) {
					a.Project.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
				}
				if front {
					s.refuses(t, asked, c.says)
					return
				}
				ch, r, err := s.askOn(t, s.w.Ports(), "", asked)
				if err != nil || r != nil {
					t.Fatalf("upgrade: %v %+v", err, r)
				}
				yesTo(t, ch)
			})
		}
	}
}

// TestAWaitingRowStaysItsRulesWhenTheOrderChangesWithAnUnreadRemoval: the first
// rulebook goes unread and the two that stay change places in one edit. Risk:
// the row of one's rule passes to the other's, and what waited comes into force.
func TestAWaitingRowStaysItsRulesWhenTheOrderChangesWithAnUnreadRemoval(t *testing.T) {
	t.Parallel()
	s := waitingThree(t, 2, 2)
	if got := s.waiting(t); got != "third:std.errors.1" {
		t.Fatalf("the rows that wait are %q", got)
	}
	s.gone(t, 0)
	s.repin(t, func(pin map[string]any) { slices.Reverse(pin["rulebooks"].([]any)) })
	s.movedUnread(t, "fixture-parent")
	if got := s.waiting(t); got != "std.errors.1" {
		t.Errorf("the rows that wait are %q, want the third's rule by its id alone", got)
	}
}

// TestALineIsHeldToTheReadFirstRulebookWhereALaterOneGoesUnread: a later
// rulebook goes unread and the order of the two that stay changes in one edit.
// The old first one was read, so the refusal says which rule the id meant.
// Risk: a person is told the id may have been the rule of the one taken out.
func TestALineIsHeldToTheReadFirstRulebookWhereALaterOneGoesUnread(t *testing.T) {
	t.Parallel()
	s := waitingThree(t, -1)
	s.gone(t, 1)
	s.repin(t, func(pin map[string]any) { slices.Reverse(pin["rulebooks"].([]any)) })
	s.with(t, project.ExemptionsFile, `{"exemptions":[{"rule":"std.errors.2","reason":"r","owner":"o","expires":"2027-01-31"}]}`)
	s.refuses(t, func(a *coreapi.UpgradeAsk) { a.Unread = "second" }, "which means std.errors.2 of fixture-parent and would mean std.errors.2 of third")
}

// placed are the lines of the placed tool files, without the key that the
// second rulebook alone sets.
func (s severalProject) placed(t *testing.T) string {
	t.Helper()
	var lines []string
	for _, f := range s.lock(t).Tools {
		for line := range strings.Lines(mustFile(t, s.w, s.root, f.Path)) {
			if !strings.Contains(line, "max-own") {
				lines = append(lines, line)
			}
		}
	}
	return strings.Join(lines, "")
}

// TestALaterRulebooksOwnWaitingRowGoesWithItUnread: a rule of an earlier
// rulebook with the same id is another rule, as a shared one stands under the
// earlier one's name. Risk: a rulebook whose source is gone can never be taken
// out.
func TestALaterRulebooksOwnWaitingRowGoesWithItUnread(t *testing.T) {
	t.Parallel()
	for name, third := range map[string]bool{"two rulebooks": false, "a third without the rule": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			book := followedBook(t)
			book.Identity.Name = "third"
			limitedBook(&book)
			book.Rules = slices.Clone(book.Rules[1:])
			book.Rules[0].Statement += " Third."
			if third {
				s.w.CommitTip(unreadThird, "withdrawn.json", jsonLine(noneOut))
				s.boundRelease(t, unreadThird, "1.0.0", book)
				s.repin(t, func(pin map[string]any) {
					pin["rulebooks"] = append(pin["rulebooks"].([]any), map[string]any{"name": "third", "source": unreadThird, "version": "1.0.0"})
				})
				s.moved(t, "")
			}
			s.gain(t, book, 1, 1)
			if got := s.waiting(t); got != "second:std.errors.1" {
				t.Fatalf("the rows that wait are %q", got)
			}
			was := s.placed(t)
			s.gone(t, 1)
			s.movedUnread(t, "second")
			if got := s.waiting(t); got != "" {
				t.Errorf("the rows that wait are %q, want none", got)
			}
			if now := s.placed(t); now != was {
				t.Errorf("the settings of the rules that stay moved:\n%s\nwere:\n%s", now, was)
			}
		})
	}
}
