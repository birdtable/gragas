package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// The rows of the rules that wait follow a rule to the id it has today. A
// private rulebook's rule that was renamed, its old id given to a rule of
// another rulebook, is followed by its written words: held back, the two read
// alike and the row would go to the other rule.
func TestARowOfAPrivateRuleIsNotFollowedToAnotherRule(t *testing.T) {
	t.Parallel()
	release := func(rules ...model.Rule) pinnedRelease {
		book := model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: rules}
		return pinnedRelease{whole: model.Whole(book)}
	}
	from := release(model.Rule{ID: "std.errors.2", Books: []string{"second"}, From: "company", Statement: "One statement."})
	to := release(
		model.Rule{ID: "std.errors.2", Books: []string{"second"}, From: "wider", Statement: "Another statement."},
		model.Rule{ID: "std.errors.22", Books: []string{"second"}, From: "company", Statement: "One statement.", Aliases: []model.RuleID{"std.errors.2"}},
	)
	got := renamedSince(from, &to, releaseIdentities(to), from.book().Rules, to.book().Rules)
	if want := []model.RuleID{"std.errors.22"}; !slices.Equal(got["std.errors.2"], want) {
		t.Errorf("std.errors.2 is followed to %v, want %v", got["std.errors.2"], want)
	}
}
