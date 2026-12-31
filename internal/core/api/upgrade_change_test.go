package coreapi_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const changedLine = `{"rule": "std.errors.1", "value": 20, "reason": "r"}`

// limits is a project on 1.0.0 with line in its pin's change, whose std.errors.1
// has the limit 10, and next's in release 1.2.0.
func limits(t *testing.T, line string, next int) upProject {
	t.Helper()
	return upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0",
		files: map[string]string{pinFile: strings.Replace(upPin("1.0.0"), "\n  ]\n}\n", "\n  ],\n  \"change\": [\n    "+line+"\n  ]\n}\n", 1)},
		ships: func(files map[string]string) {
			limit := 10
			if strings.Contains(files["package.json"], "1.2.0") {
				limit = next
			}
			var book map[string]any
			if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil {
				t.Fatal(err)
			}
			for _, r := range book["book"].(map[string]any)["rules"].([]any) {
				if rule := r.(map[string]any); rule["id"] == "std.errors.1" {
					rule["bindings"] = []any{map[string]any{"tool": "standin", "target": "source", "key": "max-errors",
						"value": limit, "severity": "error", "rung": 1, "run_point": "commit"}}
				}
			}
			out, err := json.Marshal(book)
			if err != nil {
				t.Fatal(err)
			}
			files["rulebook.json"] = string(out)
		}}
}

// TestAMovedValueIsAskedOnce: a release that gives a changed rule another value
// names the three values. Unanswered, the project's holds, was is written and
// the lock keeps the question; kept writes the new value; followed takes the
// line out.
// Planted failure: the line is taken as answered when nobody was asked.
func TestAMovedValueIsAskedOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer, becomes string
		pin             []string
		asked           int
	}{
		"nobody to ask": {"", "the question is open", []string{`"value": 20`, `"was": 10`}, 1},
		"kept":          {model.ValueKeep, "kept", []string{`"value": 20`, `"was": 12`}, 0},
		"followed":      {model.ValueFollow, "followed", nil, 0},
	} {
		u := limits(t, changedLine, 12)
		w := upWorld(t, u)
		ch := planned(t, w, u)
		out, ok := ch.Preview(t.Context())
		open := ch.OpenValues()
		if !ok || len(open) != 1 || !strings.Contains(open[0], "was 10 and is 12, yours is 20") {
			t.Fatalf("%s: open %+v (%v)", name, open, out)
		}
		if c.answer != "" {
			ch.AnswerValue(0, c.answer)
			if out, ok = ch.Preview(t.Context()); !ok || len(ch.OpenValues()) != 0 {
				t.Fatalf("%s: still open %+v (%v)", name, ch.OpenValues(), out)
			}
		}
		said := titledLines(out.Plan, project.UpgradeValues)
		if len(said) != 1 || !strings.Contains(said[0], "was 10 and is 12, the project's is 20: "+c.becomes) {
			t.Errorf("%s: the plan says %q", name, said)
		}
		if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("%s: the upgrade ended %+v (%v)", name, done, done.Refusal)
		}
		pin := upFiles(w)[pinFile]
		for _, want := range c.pin {
			if !strings.Contains(pin, want) {
				t.Errorf("%s: want %s in the pin\n%s", name, want, pin)
			}
		}
		if c.pin == nil && strings.Contains(pin, "change") {
			t.Errorf("%s: the line is still in the pin\n%s", name, pin)
		}
		if got := askedRows(t, w); len(got) != c.asked {
			t.Errorf("%s: the lock keeps %+v, want %s rows", name, got, strconv.Itoa(c.asked))
		}
	}
}

// TestAValueTheReleaseLeavesIsNotAsked: a release that does not touch the
// rule's value asks nothing and leaves the line's bytes.
// Planted failure: every line is asked about at every move.
func TestAValueTheReleaseLeavesIsNotAsked(t *testing.T) {
	t.Parallel()
	u := limits(t, changedLine, 10)
	w := upWorld(t, u)
	ch := planned(t, w, u)
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	if pin := upFiles(w)[pinFile]; !strings.Contains(pin, changedLine) || len(ch.OpenValues()) != 0 || len(askedRows(t, w)) != 0 {
		t.Errorf("the line was touched or asked about:\n%s", pin)
	}
}

// TestWordsWhoseRuleMovedAreAskedOnce: a release that moves a value of a rule
// the pin words asks once, though the line changes no value. Unanswered, the
// words hold and the lock keeps the question; kept writes was_words; followed
// takes out the value and the sentence together.
// Planted failure: only a line with a value is asked about.
func TestWordsWhoseRuleMovedAreAskedOnce(t *testing.T) {
	t.Parallel()
	const words = `{"rule": "std.errors.1", "sentence": "Keep the limit.", "reason": "r"}`
	const both = `{"rule": "std.errors.1", "value": 20, "sentence": "Keep the limit.", "reason": "r"}`
	for name, c := range map[string]struct {
		line, answer string
		pin          []string
		asked        int
	}{
		"nobody to ask":                 {words, "", []string{`"sentence": "Keep the limit."`, `"was_words"`}, 1},
		"kept":                          {words, model.ValueKeep, []string{`"sentence": "Keep the limit."`, `"was_words"`}, 0},
		"followed":                      {words, model.ValueFollow, nil, 0},
		"a value and a sentence follow": {both, model.ValueFollow, nil, 0},
		"a value and a sentence wait":   {both, "", []string{`"value": 20`, `"was": 10`, `"sentence": "Keep the limit."`}, 1},
	} {
		u := limits(t, c.line, 12)
		w := upWorld(t, u)
		ch := planned(t, w, u)
		out, ok := ch.Preview(t.Context())
		open := ch.OpenValues()
		if !ok || len(open) != 1 || !strings.Contains(open[0], "std.errors.1's value; follow takes out") {
			t.Fatalf("%s: open %+v (%v)", name, open, out)
		}
		if c.answer != "" {
			ch.AnswerValue(0, c.answer)
			if out, ok = ch.Preview(t.Context()); !ok || len(ch.OpenValues()) != 0 {
				t.Fatalf("%s: still open %+v (%v)", name, ch.OpenValues(), out)
			}
		}
		if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("%s: the upgrade ended %+v (%v)", name, done, done.Refusal)
		}
		pin := upFiles(w)[pinFile]
		for _, want := range c.pin {
			if !strings.Contains(pin, want) {
				t.Errorf("%s: want %s in the pin\n%s", name, want, pin)
			}
		}
		if c.pin == nil && strings.Contains(pin, "change") {
			t.Errorf("%s: the line is still in the pin\n%s", name, pin)
		}
		if got := askedRows(t, w); len(got) != c.asked {
			t.Errorf("%s: the lock keeps %+v, want %s rows", name, got, strconv.Itoa(c.asked))
		}
	}
}

func titledLines(p model.Plan, title string) []string {
	for _, s := range p.Sections {
		if s.Title == title {
			return s.Lines
		}
	}
	return nil
}

func askedRows(t *testing.T, w *porttest.World) []model.LockAsked {
	t.Helper()
	var lock model.LockRecord
	if err := json.Unmarshal([]byte(upFiles(w)[upLock]), &lock); err != nil {
		t.Fatal(err)
	}
	return lock.Asked
}

// TestPresetWritesWhatAChangeReplaced: a line a person added holds was, the
// release's value, once gragas has written the pin.
// Planted failure: was is written by an upgrade alone.
func TestPresetWritesWhatAChangeReplaced(t *testing.T) {
	t.Parallel()
	u, _ := changedUpgrade(t)
	u.bare = true
	w, _, _, change := presetIn(t, u)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("preset ended %+v (%v)", done, done.Refusal)
	}
	if pin, _ := w.File(upRepo, pinFile); !strings.Contains(pin, `"was"`) {
		t.Errorf("the pin has no was:\n%s", pin)
	}
}

// TestFollowingAWaitingRuleLeavesItWaiting: a rule whose new value waits is
// asked about with that value, and follow takes the line out without putting
// the value in force: raise does that.
// Planted failure: following a changed line raises the rule.
func TestFollowingAWaitingRuleLeavesItWaiting(t *testing.T) {
	t.Parallel()
	u, to := upgradeThatWaits(t)
	u.files[pinFile] = strings.Replace(u.files[pinFile], "\n  ]\n}\n", "\n  ],\n  \"change\": [\n    "+changedLine+"\n  ]\n}\n", 1)
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w))
		approvesShipped(w, to)
	}
	w := upWorld(t, u)
	ch := planned(t, w, u)
	out, ok := ch.Preview(t.Context())
	open := ch.OpenValues()
	if !ok || len(open) != 1 || !strings.Contains(open[0], "was 10 and is 9") {
		t.Fatalf("open %+v (%v)", open, out)
	}
	ch.AnswerValue(0, model.ValueFollow)
	if _, ok = ch.Preview(t.Context()); !ok {
		t.Fatal("the plan was not made again")
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	var lock model.LockRecord
	if err := json.Unmarshal([]byte(upFiles(w)[upLock]), &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.Waits) == 0 || lock.Waits[0].Rule != "std.errors.1" || strings.Contains(upFiles(w)[pinFile], `"change"`) {
		t.Errorf("waits %+v, pin\n%s", lock.Waits, upFiles(w)[pinFile])
	}
}

// TestAWasWrittenByHandIsNotBelieved: an upgrade takes a line's was only where
// the release before gives that value or the lock holds the question. A wrong
// one hides no move, and makes none.
// Planted failure: the line's was is the old value, whoever wrote it.
func TestAWasWrittenByHandIsNotBelieved(t *testing.T) {
	t.Parallel()
	line := func(was string) string {
		return strings.Replace(changedLine, `"value": 20`, `"value": 20, "was": `+was, 1)
	}
	for name, c := range map[string]struct {
		was, open, row string
		next, asked    int
	}{
		"the new value hides no move": {"12", "was 10 and is 12", `"was": 10`, 12, 1},
		"a value never held asks not": {"7", "", `"was": 7`, 10, 0},
		"an open question is kept":    {"8", "was 8 and is 10", `"was": 8`, 10, 1},
	} {
		u := limits(t, line(c.was), c.next)
		if c.was == "8" {
			lock := heldAt(t, u, "1.0.0")[upLock]
			u.files[upLock] = strings.Replace(lock, "{", `{"asked":[{"key":"max-errors","tool":"standin","was":"8"}],`, 1)
		}
		w := upWorld(t, u)
		ch := planned(t, w, u)
		out, ok := ch.Preview(t.Context())
		if !ok {
			t.Fatalf("%s: %+v", name, out)
		}
		open := ch.OpenValues()
		if c.open == "" && len(open) != 0 || c.open != "" && (len(open) != 1 || !strings.Contains(open[0], c.open)) {
			t.Errorf("%s: open %+v", name, open)
		}
		if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("%s: the upgrade ended %+v (%v)", name, done, done.Refusal)
		}
		if pin := upFiles(w)[pinFile]; !strings.Contains(pin, c.row) {
			t.Errorf("%s: want %s in the pin\n%s", name, c.row, pin)
		}
		if got := askedRows(t, w); len(got) != c.asked {
			t.Errorf("%s: the lock keeps %+v", name, got)
		}
	}
}

// TestANestedProjectsOpenQuestionIsSaid: a nested project is never asked, so
// its open question is among the rows the answer holds, with its folder.
// Planted failure: the rows are the asked project's alone.
func TestANestedProjectsOpenQuestionIsSaid(t *testing.T) {
	t.Parallel()
	u := limits(t, changedLine, 12)
	nested := heldAt(t, u, "1.0.0")
	nested[pinFile] = u.files[pinFile]
	u = u.nesting(map[string]map[string]string{nestWeb: nested})
	w := upWorld(t, u)
	ch := planned(t, w, u)
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("%+v", out)
	}
	rows := ch.OpenRows()
	if len(ch.OpenValues()) != 1 || len(rows) != 2 || !strings.HasPrefix(rows[1], nestWeb+": change of std.errors.1: ") {
		t.Errorf("asked %+v, said %q", ch.OpenValues(), rows)
	}
}

// TestAnOpenQuestionFollowsItsSettingsKey: an upgrade to a release that gives
// the rule's setting another key finds the question the lock holds open under
// the key before, and holds it under the new one.
// Planted failure: the question is looked for under the new key alone.
func TestAnOpenQuestionFollowsItsSettingsKey(t *testing.T) {
	t.Parallel()
	for name, next := range map[string]int{"the value left": 10, "another value": 12} {
		u := limits(t, strings.Replace(changedLine, `"value": 20`, `"value": 20, "was": 8`, 1), next)
		ships := u.ships
		u.ships = func(files map[string]string) {
			// check holds the pin's part to the release
			files["rulebook.json"] = withThePart(t, files["rulebook.json"])
			ships(files)
			if strings.Contains(files["package.json"], "1.2.0") {
				files["rulebook.json"] = strings.ReplaceAll(files["rulebook.json"], `"max-errors"`, `"max-lines"`)
			}
		}
		lock := heldAt(t, u, "1.0.0")[upLock]
		u.files[upLock] = strings.Replace(lock, "{", `{"asked":[{"key":"max-errors","tool":"standin","was":"8"}],`, 1)
		w := upWorld(t, u)
		ch := planned(t, w, u)
		if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("%s: the upgrade ended %+v (%v)", name, done, done.Refusal)
		}
		if pin := upFiles(w)[pinFile]; !strings.Contains(pin, `"was": 8`) {
			t.Errorf("%s: the pin lost the question's was\n%s", name, pin)
		}
		want := []model.LockAsked{{Tool: "standin", Key: "max-lines", Was: "8"}}
		if got := askedRows(t, w); !slices.Equal(got, want) {
			t.Errorf("%s: the lock keeps %+v, want %+v", name, got, want)
		}
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, u.asked(w))
		if err != nil {
			t.Fatalf("%s: check: %v", name, err)
		}
		for _, f := range got.Findings {
			if strings.Contains(f.Msg, "gragas's to write") {
				t.Errorf("%s: check finds %s", name, f.Msg)
			}
		}
	}
}
