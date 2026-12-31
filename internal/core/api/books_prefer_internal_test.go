package coreapi

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// lowerIsTighter ranks the key "limit", and no other: a lower number is
// stricter.
func lowerIsTighter(key string, preset, found canon.Value) plugin.Word {
	p, f := valueShown(preset), valueShown(found)
	switch {
	case key != "limit":
		return plugin.WordUnknown
	case p == f:
		return plugin.WordSame
	case f < p:
		return plugin.WordTighter
	}
	return plugin.WordWeaker
}

// TestWhatHoldsOfASettingTwoRulebooksSetTwoWays: a line of change given for
// these values holds, else the rulebook preferred where its value is not
// looser, else the stricter value, else nothing. Risk: a looser value is taken
// with no person's yes.
func TestWhatHoldsOfASettingTwoRulebooksSetTwoWays(t *testing.T) {
	t.Parallel()
	sides := []bookValue{{book: "public", value: 9}, {book: "company", value: 5}}
	line := &project.Changed{Line: model.PinChange{Value: 7, Line: 3}}
	for name, c := range map[string]struct {
		key    string
		line   *project.Changed
		prefer []string
		by     decidedBy
		holds  any
	}{
		"the stricter":            {key: "limit", by: byStricter, holds: 5},
		"preferred and stricter":  {key: "limit", prefer: []string{"company"}, by: byPrefer, holds: 5},
		"preferred but looser":    {key: "limit", prefer: []string{"public"}, by: byStricter, holds: 5},
		"a line over the looser":  {key: "limit", line: line, prefer: []string{"company"}, by: byLine, holds: 7},
		"not ranked":              {key: "style", by: byNothing},
		"not ranked, preferred":   {key: "style", prefer: []string{"public"}, by: byNothing},
		"not ranked, over a line": {key: "style", line: line, by: byLine, holds: 7},
		"preferred not in it":     {key: "limit", prefer: []string{"other"}, by: byStricter, holds: 5},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := settle(bookSettled{tool: "a", key: c.key, sides: sides}, c.line, c.prefer, lowerIsTighter)
			if got.by != c.by || got.holds != c.holds {
				t.Errorf("by %d holds %v, want by %d holds %v", got.by, got.holds, c.by, c.holds)
			}
		})
	}
}

// TestALineOverTwoRulebooksAnswersWhileTheirValuesStand: a line is not the
// answer once a value it names moved, or a rulebook it doesn't name disagrees.
// Risk: a person's word holds over a value they never saw.
func TestALineOverTwoRulebooksAnswersWhileTheirValuesStand(t *testing.T) {
	t.Parallel()
	line := model.PinChange{Value: 5, Over: []model.PinOver{{Book: "public", Value: 9}, {Book: "company", Value: 5}}}
	public, company := bookValue{book: "public", value: 9}, bookValue{book: "company", value: 5}
	for name, c := range map[string]struct {
		values []bookValue
		moved  []string
	}{
		"as given":                  {values: []bookValue{company, public}},
		"a third that agrees":       {values: []bookValue{company, public, {book: "team", value: 5}}},
		"a value moved":             {values: []bookValue{company, {book: "public", value: 8}}, moved: []string{"public now has 8, not 9"}},
		"a value gone":              {values: []bookValue{company}, moved: []string{"public gives it no value now, not 9"}},
		"a third that doesn't":      {values: []bookValue{company, public, {book: "team", value: 6}}, moved: []string{"team has 6, which the line was not given for"}},
		"a third with a side given": {values: []bookValue{company, public, {book: "team", value: 9}}, moved: []string{"team has 9, which the line was not given for"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if moved := lineMoved(line, c.values, lowerIsTighter, "limit"); !slices.Equal(moved, c.moved) {
				t.Errorf("moved %q, want %q", moved, c.moved)
			}
		})
	}
}

// TestTheBookHoldsWhatHoldsOfTwoRulebooks: each rule that sets the setting
// holds the value that holds, another setting and the book read are as they
// were. Risk: the build takes the looser value of one rulebook all the same.
func TestTheBookHoldsWhatHoldsOfTwoRulebooks(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, limit, other int) model.Rule {
		return model.Rule{ID: id, Bindings: []model.Binding{{Tool: "a", Key: "limit", Value: limit}, {Tool: "a", Key: "other", Value: other}}}
	}
	book := model.Book{Rules: []model.Rule{rule("one", 9, 1), rule("two", 5, 2), rule("skipped", 8, 3)}}
	got := bookWith(book, book.Rules[:2], []bookSettled{{tool: "a", key: "limit", by: byStricter, holds: 5}})
	values := func(b model.Book) []any {
		var out []any
		for _, r := range b.Rules {
			out = append(out, r.Bindings[0].Value, r.Bindings[1].Value)
		}
		return out
	}
	if want := []any{5, 1, 5, 2, 8, 3}; !slices.Equal(values(got), want) {
		t.Errorf("the book holds %v, want %v", values(got), want)
	}
	if want := []any{9, 1, 5, 2, 8, 3}; !slices.Equal(values(book), want) {
		t.Errorf("the book read holds %v, want %v", values(book), want)
	}
}

// TestCheckSaysASettingOnlyTheRankingHolds: a setting a line or prefer answers
// is not said; one only the stricter value holds is, with the line; and a line
// given over values that moved is named with the value and what holds. Risk: a
// line stops holding and nobody is told.
func TestCheckSaysASettingOnlyTheRankingHolds(t *testing.T) {
	t.Parallel()
	sides := []bookValue{{book: "public", rule: "one", value: 9}, {book: "company", rule: "two", value: 5}}
	s := func(key string, by decidedBy) bookSettled {
		return bookSettled{tool: "a", key: key, sides: sides, by: by, holds: 5}
	}
	const answer = `public has 9 and company has 5: the stricter, 5, holds until a line of change answers, with rule one, tool a, key %s, value 9, over [{"book": "public", "value": 9}, {"book": "company", "value": 5}] and a reason`
	got := conflictRows(
		[]bookSettled{s("lined", byLine), s("preferred", byPrefer), s("ranked", byStricter), s("moved", byStricter)},
		[]staleLine{
			{line: 4, rule: "one", tool: "a", key: "moved", moved: []string{"public now has 9, not 8"}},
			{line: 6, rule: "one", tool: "a", key: "gone", moved: []string{"public gives it no value now, not 8"}},
		}, asIs)
	want := []string{
		"line 4 of the pin, change of one: it answers a moved no more, as public now has 9, not 8; " + fmt.Sprintf(answer, "moved"),
		"line 6 of the pin, change of one: it answers a gone no more, as public gives it no value now, not 8; the rulebooks' own values hold: take the line out or give it over the values they have",
		"a ranked: " + fmt.Sprintf(answer, "ranked"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
	// check says each row through the guard that hides a login
	for _, row := range got {
		if said := memberSaid(nil, row); said != row {
			t.Errorf("%q is said as %q", row, said)
		}
	}
}

// TestExplainSaysWhichRulebookHolds: a rule named is told what each rulebook
// gives its setting, which holds and by what, and a line that no longer
// answers; that line is no difference of the project's. Risk: explain shows one
// rulebook's value as if no other had one.
func TestExplainSaysWhichRulebookHolds(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "one", Bindings: []model.Binding{{Tool: "a", Key: "limit"}}},
		{ID: "other", Bindings: []model.Binding{{Tool: "a", Key: "limit"}}},
	}
	done := []bookSettled{{tool: "a", key: "limit", sides: []bookValue{{book: "public", value: 9}, {book: "company", value: 5}}, by: byLine, holds: 9, line: 4}}
	stale := []staleLine{{line: 6, at: 1, tool: "a", key: "limit", moved: []string{"public now has 9, not 8"}}}
	got := booksSaid(map[model.RuleID]bool{"one": true}, rules, done, stale, asIs)
	want := []string{
		"one a limit: public has 9 and company has 5: 9 holds, by line 4 of the pin",
		"one: line 6 of the pin answers a limit no more, as public now has 9, not 8",
	}
	if !slices.Equal(got, want) {
		t.Errorf("explain says %q, want %q", got, want)
	}
	l := project.Loaded{Pin: model.Pin{Changes: []model.PinChange{{Rule: "one", Line: 4}, {Rule: "one", Line: 6}}}}
	if left := withoutStale(l, stale).Pin.Changes; len(left) != 1 || left[0].Line != 4 || len(l.Pin.Changes) != 2 {
		t.Errorf("the lines left are %v of %v", left, l.Pin.Changes)
	}
}

// TestAnAnswerAtTheTerminalAnswersItsSettingAlone: a rule set two ways at two
// keys is asked about at each, and each line holds the value and the reason
// given for its key. Risk: an answer for one key is written for another, a
// looser value under a reason given for something else.
func TestAnAnswerAtTheTerminalAnswersItsSettingAlone(t *testing.T) {
	t.Parallel()
	two := func(key string) bookSettled {
		return bookSettled{tool: "tool", key: key, sides: []bookValue{
			{book: "one", rule: "a.1", value: int64(5)}, {book: "two", rule: "two:a.1", value: int64(9)},
		}}
	}
	lower := func(_ string, preset, found canon.Value) plugin.Word {
		switch p, f := valueShown(preset), valueShown(found); {
		case p == f:
			return plugin.WordSame
		case f < p:
			return plugin.WordTighter
		}
		return plugin.WordWeaker
	}
	for name, c := range map[string]struct {
		rank     func(string, canon.Value, canon.Value) plugin.Word
		unranked bool
		answers  []BookChoice
		lines    []string
	}{
		"unranked, a rulebook each": {
			func(string, canon.Value, canon.Value) plugin.Word { return plugin.WordUnknown }, true,
			[]BookChoice{{Book: "one", Rule: "a.1"}, {Book: "two", Rule: "two:a.1"}},
			[]string{"max 5 the value of one, chosen for the project", "min 9 the value of two, chosen for the project"},
		},
		"looser, a reason each": {
			lower, false,
			[]BookChoice{{Book: "two", Rule: "two:a.1", Reason: "first"}, {Book: "two", Rule: "two:a.1", Reason: "second"}},
			[]string{"max 9 first", "min 9 second"},
		},
	} {
		done := []bookSettled{two("max"), two("min")}
		if !c.unranked {
			done[0].by, done[1].by = byStricter, byStricter
		}
		asks := 0
		a := &BookAnswers{Ask: func(context.Context, BookQuestion) (BookChoice, error) {
			asks++
			return c.answers[asks-1], nil
		}}
		rank := func(string) link.Rank { return c.rank }
		prefer := []string{"two"}
		choices, err := a.asked(t.Context(), done, prefer, rank)
		if err != nil {
			t.Fatal(err)
		}
		pin, _, err := writeChoices(model.Pin{}, done, choices, nil, rank, func(model.PinChange) error { return nil })
		var lines []string
		for _, k := range pin.Changes {
			lines = append(lines, fmt.Sprintf("%s %v %s", k.Key, k.Value, k.Reason))
		}
		if err != nil || asks != 2 || !slices.Equal(lines, c.lines) {
			t.Errorf("%s: asked %d times, wrote %q, %v; want %q", name, asks, lines, err, c.lines)
		}
	}
}

// TestAnAnswerGivenAgainKeepsTheOtherAnswers: in a pin written on one line two
// settings are answered, and answering one again takes out that line alone.
// Risk: a person's other answers go with it, and nothing is said.
func TestAnAnswerGivenAgainKeepsTheOtherAnswers(t *testing.T) {
	t.Parallel()
	sides := []bookValue{{book: "public", rule: "one", value: 9}, {book: "company", rule: "one", value: 5}}
	over := []model.PinOver{{Book: "public", Value: 9}, {Book: "company", Value: 5}}
	line := func(tool string, value int) model.PinChange {
		return model.PinChange{Rule: "one", Tool: tool, Key: "limit", Value: value, Reason: "ours", Over: over, Line: 1}
	}
	pin := model.Pin{Changes: []model.PinChange{line("a", 9), line("b", 9)}}
	var done []bookSettled
	for at, k := range pin.Changes {
		done = append(done, settle(bookSettled{tool: k.Tool, key: k.Key, sides: sides}, &project.Changed{Line: k, At: at}, nil, lowerIsTighter))
	}
	choose := []BookChoice{{Book: "company", Rule: "one", Tool: "b", Key: "limit"}}
	got, _, err := writeChoices(pin, done, choose, nil, func(string) link.Rank { return lowerIsTighter }, func(model.PinChange) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Changes) != 2 || got.Changes[0].Tool != "a" || got.Changes[0].Value != 9 || got.Changes[1].Tool != "b" || got.Changes[1].Value != 5 {
		t.Errorf("the lines of change are %+v", got.Changes)
	}
	// a line that answers no more is set aside alone, too
	left := withoutStale(project.Loaded{Pin: pin}, []staleLine{{line: 1, at: 1, tool: "b", key: "limit"}}).Pin.Changes
	if len(left) != 1 || left[0].Tool != "a" {
		t.Errorf("the lines left are %+v", left)
	}
}
