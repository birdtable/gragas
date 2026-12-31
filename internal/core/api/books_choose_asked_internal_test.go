package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAChosenLineKeepsWhoAgreed: a project wrote approved_by on the line that
// answers a setting, and the same choice given again keeps it, so the asked
// field is there. A choice of the other value holds nothing of that line, and
// is refused. Risk: a repeated --choose takes out who agreed, or one approval
// is carried to another value.
func TestAChosenLineKeepsWhoAgreed(t *testing.T) {
	t.Parallel()
	const name, other = "std.errors.4", "second:std.errors.4"
	asking := project.AskingOf(model.Pin{Require: []string{project.FieldApprovedBy}}, model.Book{})
	over := []model.PinOver{{Book: "first", Value: "a"}, {Book: "second", Value: "b"}}
	was := model.PinChange{Rule: name, Tool: "t", Key: "k", Value: "a", Over: over, Reason: "ours", ApprovedBy: "lead", Line: 7}
	done := func() []bookSettled {
		return []bookSettled{{tool: "t", key: "k", by: byLine, line: 7, sides: []bookValue{
			{book: "first", value: "a", rule: name}, {book: "second", value: "b", rule: other},
		}}}
	}
	write := func(c BookChoice) (model.Pin, error) {
		pin, _, err := writeChoices(model.Pin{Changes: []model.PinChange{was}}, done(), []BookChoice{c}, nil,
			func(string) link.Rank { return nil }, asking.RefuseChange)
		return pin, err
	}
	pin, err := write(BookChoice{Book: "first", Rule: name})
	if err != nil || len(pin.Changes) != 1 || pin.Changes[0].ApprovedBy != "lead" || pin.Changes[0].Reason != "ours" {
		t.Errorf("the same choice again: %+v, %v; want the line as it was", pin.Changes, err)
	}
	_, err = write(BookChoice{Book: "second", Rule: other, Reason: "theirs"})
	if err == nil || !strings.Contains(err.Error(), "needs approved_by") {
		t.Errorf("the other value: %v, want a refusal for approved_by", err)
	}
	// values that print alike are not one value
	for name, c := range map[string]struct{ agreed, now any }{
		"one word and two": {[]any{"a b"}, []any{"a", "b"}},
		"text and number":  {"1", 1.0},
	} {
		held := model.PinChange{Rule: "r", Value: c.agreed, ApprovedBy: "lead"}
		for _, line := range []model.PinChange{
			{Rule: "r", Value: c.now},
			{Rule: "r", Value: c.agreed, Over: []model.PinOver{{Book: "first", Value: c.now}}},
		} {
			before := held
			before.Over = slices.Clone(line.Over)
			if len(before.Over) > 0 {
				before.Over[0].Value = c.agreed
			}
			if got := sameAnswer(line, false, []model.PinChange{before}); got.ApprovedBy != "" {
				t.Errorf("%s: %v over %v takes the approval of %v over %v", name, line.Value, line.Over, before.Value, before.Over)
			}
		}
	}
}

// TestARefusedChangeLineHidesAListedName: the line shown to fill in holds no
// listed name, whichever word of it holds one. Risk: the refusal prints a name
// the list keeps off every screen.
func TestARefusedChangeLineHidesAListedName(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	asking := project.AskingOf(model.Pin{Require: []string{project.FieldReviewBy}}, model.Book{})
	err := lineRefused(asking.RefuseChange(model.PinChange{
		Rule: name + ".errors.1", Tool: name + "-tool", Key: name + "-key",
		Value:  []any{name, map[string]any{name: name}},
		Over:   []model.PinOver{{Book: name, Value: name}},
		Reason: name, Owner: name, ApprovedBy: name,
	}), func(s string) string { return strings.ReplaceAll(s, name, "[masked]") })
	if err == nil || strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), `rule [masked].errors.1, tool [masked]-tool, key [masked]-key`) || !strings.Contains(err.Error(), `into "change" of .gragas/pin.json`) || !strings.Contains(err.Error(), `"book":"[masked]"`) {
		t.Errorf("the refusal: %v; want the line with no %s", err, name)
	}
}
