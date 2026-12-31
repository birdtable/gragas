package check

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnOwnLineIsSaidWithHowItStandsAndWhere. Risk: a person can't tell a line
// that loosens a rule from one the plugin couldn't rank.
func TestAnOwnLineIsSaidWithHowItStandsAndWhere(t *testing.T) {
	t.Parallel()
	for word, want := range map[model.OwnWord]string{
		model.OwnWeaker:   "own line weaker than the release at a.json:3",
		model.OwnDiffers:  "own line with another setting at a.json:3",
		model.OwnUnjudged: "own line that can't be ranked against the release at a.json:3",
	} {
		got := differenceSaid(model.RuleDifference{Kind: model.DiffOwnLine, Path: "a.json", Word: word, Line: 3})
		if got != want {
			t.Errorf("%s: %q, want %q", word, got, want)
		}
	}
}

// TestAStateNotKnownIsSaidInWordsAndOwnLinesOnceAsNotListed. Risk: a rule
// nobody judged reads as held, or a missing own line as none.
func TestAStateNotKnownIsSaidInWordsAndOwnLinesOnceAsNotListed(t *testing.T) {
	t.Parallel()
	row := model.ListedRule{Rule: "a.b.1", Strength: model.Must, Status: model.Active, State: model.StateUnknown,
		Was: &model.RuleStanding{Taken: model.TakenNot, Strength: model.Must, Status: model.Active},
		Now: &model.RuleStanding{Taken: model.TakenYes, Strength: model.Must, Status: model.Active}}
	other := row
	other.Rule = "a.b.2"
	got := fmt.Sprintf("%+v", listedLead([]model.ListedRule{row, other}, model.ListedSince{Ref: "old", Unasked: true}))
	for _, want := range []string{"a.b.1 (must, active): state not known; not taken, now taken", "a.b.2 (must, active): state not known"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if n := strings.Count(got, "the project's own lines are not in this list: not every tool could be asked"); n != 1 {
		t.Errorf("own lines said as not listed %d times, want 1: %s", n, got)
	}
}

// TestARuleThatStandsOtherwiseInNoFolderIsSaidInWords. Risk: "yes" for a rule
// that applies nowhere here, read as one that is held.
func TestARuleThatStandsOtherwiseInNoFolderIsSaidInWords(t *testing.T) {
	t.Parallel()
	row := model.ListedRule{Rule: "a.b.1", Strength: model.Must, Status: model.Active,
		Was: &model.RuleStanding{Taken: model.TakenYes, Strength: model.Should, Status: model.Active},
		Now: &model.RuleStanding{Taken: model.TakenYes, Strength: model.Must, Status: model.Active}}
	got := fmt.Sprintf("%+v", listedLead([]model.ListedRule{row}, model.ListedSince{Ref: "old"}))
	if want := "a.b.1 (must, active): taken, applies to no folder here; should, now must"; !strings.Contains(got, want) {
		t.Errorf("no %q in %s", want, got)
	}
}

// TestOwnLinesAreSaidAsNotListedWhereEveryStateIsKnown: a tool not asked, and
// each changed rule one the pin alone knows. Risk: a list with no own line
// read as a project with none.
func TestOwnLinesAreSaidAsNotListedWhereEveryStateIsKnown(t *testing.T) {
	t.Parallel()
	row := model.ListedRule{Rule: "a.b.1", Strength: model.Must, Status: model.Active, State: model.StateLeftOut}
	got := fmt.Sprintf("%+v", listedLead([]model.ListedRule{row}, model.ListedSince{Ref: "old", Unasked: true}))
	if !strings.Contains(got, "the project's own lines are not in this list") {
		t.Errorf("own lines not said as not listed: %s", got)
	}
}

// TestAChangedValueIsSaidNotAsASkip. Risk: the screen calls a rule with the
// project's own value skipped.
// Planted failure: the line is said as a skip.
func TestAChangedValueIsSaidNotAsASkip(t *testing.T) {
	t.Parallel()
	got := differenceSaid(model.RuleDifference{Kind: model.DiffChanged, Value: "lint a to 5", Path: "a/b", Reason: "r"})
	if want := "changed lint a to 5 in a/b because r"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
