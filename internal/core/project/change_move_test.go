package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAQuestionAboutTheProjectsWords is the one question a release that moved a
// worded rule asks, and what each answer writes into the pin (spec S39, S71).
func TestAQuestionAboutTheProjectsWords(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, sentence, why string, value float64) model.Rule {
		return model.Rule{ID: id, Statement: sentence, Status: model.Active, Reasoning: &model.Reasoning{Definition: why},
			Bindings: []model.Binding{{Tool: "lint", Key: "length", Value: value, Severity: model.SeverityError}}}
	}
	old := []model.Rule{rule("go.a.1", "Keep it short.", "Long is hard.", 5)}
	moved := []model.Rule{rule("go.a.1", "Keep it short.", "Long is hard.", 6)}
	reworded := []model.Rule{rule("go.a.1", "Keep it short.", "Long is slow.", 5)}
	const head = "{\n  \"change\": [\n    "
	const tail = "\n  ]\n}\n"
	for name, c := range map[string]struct {
		line         string
		change       model.PinChange
		to           []model.Rule
		answer       string
		asked, wrote string
	}{
		"kept": {line: `{"rule": "go.a.1", "sentence": "Short."}`, change: model.PinChange{Sentence: "Short."}, to: moved, answer: model.ValueKeep,
			asked: "go.a.1's value; follow takes out go.a.1's sentence", wrote: `{"rule": "go.a.1", "sentence": "Short.", "was_words": {"sentence": "Keep it short."}}`},
		"followed, and nothing is left": {line: `{"rule": "go.a.1", "sentence": "Short."}`, change: model.PinChange{Sentence: "Short."}, to: moved, answer: model.ValueFollow,
			asked: "follow takes out go.a.1's sentence", wrote: ""},
		"unanswered": {line: `{"rule": "go.a.1", "sentence": "Short."}`, change: model.PinChange{Sentence: "Short."}, to: moved,
			asked: "go.a.1's value", wrote: `{"rule": "go.a.1", "sentence": "Short.", "was_words": {"sentence": "Keep it short."}}`},
		"a value and a sentence followed": {line: `{"rule": "go.a.1", "value": 9, "sentence": "Short.", "reason_text": "Ours."}`,
			change: model.PinChange{Value: int64(9), Sentence: "Short.", ReasonText: "Ours."}, to: moved, answer: model.ValueFollow,
			asked: "follow takes out go.a.1's value and sentence", wrote: `{"rule": "go.a.1", "reason_text": "Ours.", "was_words": {"reason_text": "sha256:0a508982ec29e865023febd60880242e03c43cd991b8c93c7214ddffc73686e9"}}`},
		"the reasoning alone": {line: `{"rule": "go.a.1", "sentence": "Short.", "reason_text": "Ours."}`,
			change: model.PinChange{Sentence: "Short.", ReasonText: "Ours."}, to: reworded, answer: model.ValueFollow,
			asked: "go.a.1's reasoning; follow takes out go.a.1's reason_text", wrote: `{"rule": "go.a.1", "sentence": "Short.", "was_words": {"sentence": "Keep it short."}}`},
		"nothing of the line moved": {line: `{"rule": "go.a.1", "reason_text": "Ours."}`, change: model.PinChange{ReasonText: "Ours."}, to: moved},
	} {
		c.change.Rule = "go.a.1"
		lines := []model.PinChange{c.change}
		questions, grouped := project.WordsMove{Was: lines, Now: lines, Old: old, New: c.to}.Questions()
		if !grouped[0] {
			t.Errorf("%s: the line is not asked about here", name)
		}
		if c.asked == "" {
			if len(questions) != 0 {
				t.Errorf("%s: asked %v", name, questions)
			}
			continue
		}
		if len(questions) != 1 {
			t.Errorf("%s: %d questions, want 1", name, len(questions))
			continue
		}
		q := questions[0]
		q.Answer = c.answer
		if row := q.Row(model.Shown); !strings.Contains(row, c.asked) {
			t.Errorf("%s: asked %q, want %q", name, row, c.asked)
		}
		in := project.UpgradeInput{Words: []project.WordsQuestion{q}}
		if open := in.Asked(); (len(open) == 1) != (c.answer == "") {
			t.Errorf("%s: the lock holds %v", name, open)
		}
		got, err := project.EditChanges([]byte(head+c.line+tail), in.ChangeEdits())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c.wrote == "" {
			if strings.Contains(string(got), "go.a.1") {
				t.Errorf("%s: the line stays:\n%s", name, got)
			}
		} else if string(got) != head+c.wrote+tail {
			t.Errorf("%s: wrote\n%s\nwant the line %s", name, got, c.wrote)
		}
	}

	// rules that share a setting are one question, and an open one is asked
	// again against what the lock holds
	both := func(rules []model.Rule) []model.Rule { return append(rules, rule("go.b.1", "Be brief.", "Time.", 0)) }
	was, now := both([]model.Rule{rule("go.a.1", "Keep it short.", "Long.", 5)}), both([]model.Rule{rule("go.a.1", "Keep it short.", "Long.", 6)})
	was[1].Bindings[0].Value, now[1].Bindings[0].Value = 5.0, 6.0
	lines := []model.PinChange{{Rule: "go.a.1", Sentence: "Short."}, {Rule: "go.b.1", Sentence: "Brief."}}
	first, _ := project.WordsMove{Was: lines, Now: lines, Old: was, New: now}.Questions()
	if len(first) != 1 || len(first[0].Lines) != 2 || len(first[0].Open) != 2 {
		t.Fatalf("one setting, two worded rules: %v", first)
	}
	again, _ := project.WordsMove{Was: lines, Now: lines, Old: now, New: now, Asked: first[0].Open}.Questions()
	if len(again) != 1 || !strings.Contains(again[0].Row(model.Shown), "go.b.1's value") {
		t.Errorf("an open question is not asked again: %v", again)
	}
}

// TestAQuestionLeavesNoSentenceAgainstASetting is that follow takes the value,
// sentence and examples of every line that shares a setting, where the release
// moved one of them for any of the rules (spec S39, S71).
func TestAQuestionLeavesNoSentenceAgainstASetting(t *testing.T) {
	t.Parallel()
	rules := func(first string) []model.Rule {
		bind := []model.Binding{{Tool: "lint", Key: "length", Value: 5.0, Severity: model.SeverityError}}
		return []model.Rule{{ID: "go.a.1", Statement: first, Status: model.Active, Bindings: bind},
			{ID: "go.b.1", Statement: "Be brief.", Status: model.Active, Bindings: bind}}
	}
	for name, c := range map[string]struct {
		lines []model.PinChange
		goes  string
	}{
		"a sentence, and the other rule's value": {
			lines: []model.PinChange{{Rule: "go.a.1", Sentence: "Short."}, {Rule: "go.b.1", Value: int64(9)}},
			goes:  "follow takes out go.a.1's sentence, go.b.1's value",
		},
		"a value and a sentence, and the other rule's sentence": {
			lines: []model.PinChange{{Rule: "go.a.1", Value: int64(9), Sentence: "Short."}, {Rule: "go.b.1", Sentence: "Brief."}},
			goes:  "follow takes out go.a.1's value and sentence, go.b.1's sentence",
		},
	} {
		got, _ := project.WordsMove{Was: c.lines, Now: c.lines, Old: rules("Keep it short."), New: rules("Keep it very short.")}.Questions()
		if len(got) != 1 || !strings.Contains(got[0].Row(model.Shown), c.goes) {
			t.Errorf("%s: asked %v, want %q", name, got, c.goes)
		}
	}
}

// TestAnOpenQuestionOfAnotherRuleIsNotTheLines is a switch: the target gives the
// line's rule an id under which the lock holds a question about another rule of
// the rulebook left.
func TestAnOpenQuestionOfAnotherRuleIsNotTheLines(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, sentence string, aliases ...model.RuleID) model.Rule {
		return model.Rule{ID: id, Aliases: aliases, Statement: sentence, Status: model.Active}
	}
	line := func(name string) []model.PinChange { return []model.PinChange{{Rule: name, Sentence: "Short."}} }
	first, _ := project.WordsMove{Was: line("x.errors.1"), Now: line("x.errors.1"),
		Old: []model.Rule{rule("x.errors.1", "The first, before.")}, New: []model.Rule{rule("x.errors.1", "The first, after.")}}.Questions()
	if len(first) != 1 {
		t.Fatalf("want a question to hold open, got %v", first)
	}
	got, _ := project.WordsMove{Was: line("x.errors.2"), Now: line("x.errors.1"),
		Old:   []model.Rule{rule("x.errors.1", "The first, before."), rule("x.errors.2", "The second, kept.")},
		New:   []model.Rule{rule("x.errors.1", "The second, kept.")},
		Asked: first[0].Open}.Questions()
	if len(got) != 0 {
		t.Errorf("the rule's words did not move, yet asked %v", got)
	}
}

// TestAnOpenQuestionIsHeldByTheRulesId is that the lock holds an open question
// under the rule's id, whatever the line calls the rule, and that the question
// stays open when the next release renumbers the rule.
func TestAnOpenQuestionIsHeldByTheRulesId(t *testing.T) {
	t.Parallel()
	rules := func(id model.RuleID, value float64, aliases ...model.RuleID) []model.Rule {
		return []model.Rule{{ID: id, Aliases: aliases, Statement: "Keep it short.", Status: model.Active,
			Bindings: []model.Binding{{Tool: "lint", Key: "length", Value: value, Severity: model.SeverityError}}}}
	}
	line := func(rule string) []model.PinChange { return []model.PinChange{{Rule: rule, Sentence: "Short."}} }
	asked := func(q []project.WordsQuestion, id string) []model.LockAsked {
		t.Helper()
		if len(q) != 1 || len(q[0].Open) != 1 || q[0].Open[0].Rule != id {
			t.Fatalf("want one question, open under %s: %v", id, q)
		}
		return q[0].Open
	}

	byAlias, _ := project.WordsMove{Was: line("go.old.1"), Now: line("go.old.1"),
		Old: rules("go.a.1", 5, "go.old.1"), New: rules("go.a.1", 6, "go.old.1")}.Questions()
	held := asked(byAlias, "go.a.1")
	if _, ok := project.AskedState(held, "go.a.1", line("go.old.1")[0]); !ok {
		t.Error("check does not find the open question of a line by alias")
	}

	next, _ := project.WordsMove{Was: line("go.a.1"), Now: line("go.a.2"),
		Old: rules("go.a.1", 6), New: rules("go.a.2", 6, "go.a.1"), Asked: held}.Questions()
	asked(next, "go.a.2")
}
