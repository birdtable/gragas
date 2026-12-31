package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARuleOfAPrivateRulebookIsJudgedByItsWrittenTexts: two releases hold one
// id in another rulebook with another statement, and the project is shown
// neither statement, so the two rules as shown are alike.
//
// Planted failure: the releases are compared as the project is shown them.
func TestARuleOfAPrivateRulebookIsJudgedByItsWrittenTexts(t *testing.T) {
	t.Parallel()
	release := func(from, statement string) pinnedRelease {
		book := model.Book{Identity: model.RulebookIdentity{Private: true}, Rules: []model.Rule{{ID: "a.b.1", From: from, Statement: statement}}}
		return pinnedRelease{whole: model.Whole(book)}
	}
	was := release("one", "one statement")
	for statement, same := range map[string]bool{"one statement": true, "another statement": false} {
		now := release("two", statement)
		if got := sameAcross(was, now)(was.book().Rules[0], now.book().Rules[0]); got != same {
			t.Errorf("%q: the same rule %v, want %v", statement, got, same)
		}
	}
}
