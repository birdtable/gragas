package coreapi_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnAnsweredSettingStaysInForceAtTheNextMove: two rulebooks set one key
// two ways and the pin prefers one; the next move of a rulebook holds back
// nothing of the two rules that were in force, and check takes the lock. Risk:
// the old releases are read unanswered, the key has no value there, and two
// rules that held go off with no person's yes.
func TestAnAnsweredSettingStaysInForceAtTheNextMove(t *testing.T) {
	t.Parallel()
	for name, value := range map[string]int64{"the stricter holds": 20, "the preferred holds": 5} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := boundSeveral(t)
			s.holds(t, "prefer", []any{"second"}, nil)
			s.movedTo(t, 1, "1.1.0", func(b *model.Book) {
				b.Rules = slices.Clone(b.Rules)
				b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
				b.Rules[3].Bindings[0].Value = value
				b.Rules[3].Statement += " Apart."
			})
			was := s.movedTo(t, 0, "1.1.0", func(b *model.Book) {
				b.Rules = slices.Clone(b.Rules)
				b.Rules[2].Bindings = append(slices.Clone(b.Rules[2].Bindings), atTen("alone"))
			})
			for _, w := range s.lock(t).Waits {
				if w.Key != "alone" && w.Held == nil {
					t.Errorf("%s of %s is held at nothing", w.Key, w.Rule)
				}
			}
			s.waitsChecked(t, was)
		})
	}
}

// TestTheMergeBasesReleaseIsReadWithItsAnswer: the merge base has the
// stricter of two values in force with no line, both rulebooks move to one
// value, and the branch adds a line of change for the looser of the old two;
// check still holds the rows to what the merge base had in force. Risk: the
// old releases are read by today's pin, the looser value is taken for theirs,
// and check is red on a correct branch.
func TestTheMergeBasesReleaseIsReadWithItsAnswer(t *testing.T) {
	t.Parallel()
	s := boundSeveral(t)
	at := func(value int64) func(*model.Book) {
		return func(b *model.Book) {
			b.Rules = slices.Clone(b.Rules)
			b.Rules[3].Bindings = slices.Clone(b.Rules[3].Bindings)
			b.Rules[3].Bindings[0].Value = value
			b.Rules[3].Statement += " Apart."
		}
	}
	s.movedTo(t, 1, "1.1.0", at(20))
	was := s.movedTo(t, 1, "1.2.0", at(9))
	s.movedTo(t, 0, "1.1.0", at(9))
	if len(s.lock(t).Waits) == 0 {
		t.Fatal("no row holds the value in force")
	}
	over := []any{map[string]any{"book": "fixture-parent", "value": 10}, map[string]any{"book": "second", "value": 20}}
	s.holds(t, "change", []any{map[string]any{"rule": "std.errors.4", "tool": "standin", "key": "max-std.errors.4", "value": 20, "reason": "ours", "over": over}}, nil)
	s.waitsChecked(t, was)
}
