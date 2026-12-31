package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestThePartOfALaterRulebooksRuleIsItsFirstWord: the rulebook's name before
// the id is no word of the part. Risk: a project follows none of a later
// rulebook's rules.
func TestThePartOfALaterRulebooksRuleIsItsFirstWord(t *testing.T) {
	t.Parallel()
	for _, id := range []model.RuleID{"std.errors.4", "second:std.errors.4", "a:b.c:std.errors.4"} {
		if part := id.Part(); part != "std" {
			t.Errorf("the part of %s = %q", id, part)
		}
	}
}
