package coreapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// swLimit gives the rules of ids the limit value in the release files.
func swLimit(t *testing.T, files map[string]string, key string, value int, ids ...string) {
	t.Helper()
	var book map[string]any
	if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil {
		t.Fatal(err)
	}
	for _, r := range book["book"].(map[string]any)["rules"].([]any) {
		if rule := r.(map[string]any); slices.Contains(ids, rule["id"].(string)) {
			rule["bindings"] = []any{map[string]any{"tool": "standin", "target": "source", "key": key,
				"value": value, "severity": "error", "rung": 1, "run_point": "commit"}}
		}
	}
	out, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	files["rulebook.json"] = string(out)
}

// swLimits is a switch of a project whose pin changes rule, which the release
// left gives the limit 10 and the target next; asked are the lock's questions.
func swLimits(t *testing.T, line, key string, next int, asked string) swProject {
	t.Helper()
	s := swProject{
		ships: func(files map[string]string) {
			swLimit(t, files, "max-errors", 10, "std.errors.2", "std.errors.20", "std.errors.3")
		},
		target: func(files map[string]string) { swLimit(t, files, key, next, "std.errors.20", "std.errors.3") },
	}
	left := s.left(t)
	lock := upLockOf("1.0.0", porttest.TreeSum(left), left)
	if asked != "" {
		lock = strings.Replace(lock, `{`, `{"asked":[`+asked+`],`, 1)
	}
	s.files = map[string]string{
		pinFile: strings.Replace(upPin("1.0.0"), "\n  ]\n}\n", "\n  ],\n  \"change\": [\n    "+line+"\n  ]\n}\n", 1),
		upLock:  lock, baselinesFile: swBaselines(t),
	}
	return s
}

// TestASwitchTakesALineOfChange: a switch does with a line of change what it
// does with a skip, and what an upgrade does with a value: a rule map re-keys
// it, a rule the target lacks is named, and another value is an open question
// the lock holds, one already open with it.
// Planted failure: the switch writes the pin and never reads the lines.
func TestASwitchTakesALineOfChange(t *testing.T) {
	t.Parallel()
	const mapped = `{"rule": "std.errors.2", "value": 20, "reason": "r"}`
	const held = `{"rule": "std.errors.2", "value": 20, "was": 8, "reason": "r"}`
	for name, c := range map[string]struct {
		line, asked string
		next        int
		key, lacks  string
		pin, said   []string
		rows        []model.LockAsked
	}{
		"paired, the value left": {line: mapped, next: 10,
			pin: []string{`"rule": "std.errors.2"`, `"new": "std.errors.20"`, `"value": 20`}, said: []string{"change of std.errors.2 for the whole project: stays as written, and counts for std.errors.20"}},
		"the rule lacked": {line: `{"rule": "std.errors.3", "value": 20, "reason": "r"}`, next: 10, lacks: "std.errors.3",
			pin: []string{`"rule": "std.errors.3"`}, said: []string{"change of std.errors.3 for the whole project: orphaned, and kept: "}},
		"another value": {line: mapped, next: 12,
			pin: []string{`"rule": "std.errors.2"`, `"was": 10`}, rows: []model.LockAsked{{Tool: "standin", Key: "max-errors", Was: "10"}},
			said: []string{"was 10 and is 12, the project's is 20: the question is open"}},
		"a question open before": {line: held, asked: `{"key":"max-errors","tool":"standin","was":"8"}`, next: 10,
			pin: []string{`"rule": "std.errors.2"`, `"was": 8`}, rows: []model.LockAsked{{Tool: "standin", Key: "max-errors", Was: "8"}},
			said: []string{"was 8 and is 10, the project's is 20: the question is open"}},
		"a question open before, another key": {line: held, asked: `{"key":"max-errors","tool":"standin","was":"8"}`, next: 10, key: "max-lines",
			pin: []string{`"rule": "std.errors.2"`, `"was": 8`}, rows: []model.LockAsked{{Tool: "standin", Key: "max-lines", Was: "8"}},
			said: []string{"max-lines was 8 and is 10, the project's is 20: the question is open"}},
		"a question open before, another key and value": {line: held, asked: `{"key":"max-errors","tool":"standin","was":"8"}`, next: 12, key: "max-lines",
			pin: []string{`"rule": "std.errors.2"`, `"was": 8`}, rows: []model.LockAsked{{Tool: "standin", Key: "max-lines", Was: "8"}},
			said: []string{"max-lines was 8 and is 12, the project's is 20: the question is open"}},
	} {
		if c.key == "" {
			c.key = "max-errors"
		}
		s := swLimits(t, c.line, c.key, c.next, c.asked)
		if c.lacks != "" {
			target := s.target
			s.target = func(files map[string]string) {
				target(files)
				files["rulebook.json"] = strings.ReplaceAll(files["rulebook.json"], `"id":"`+c.lacks+`"`, `"id":"std.errors.30"`)
			}
		}
		w := s.world(t)
		ch := s.change(t, w)
		out, ok := ch.Preview(t.Context())
		if !ok {
			t.Fatalf("%s: no plan: %+v", name, out.Refusal)
		}
		said := append(titledLines(out.Plan, project.SwitchRekeyed), titledLines(out.Plan, project.UpgradeValues)...)
		for _, want := range c.said {
			if !slices.ContainsFunc(said, func(l string) bool { return strings.Contains(l, want) }) {
				t.Errorf("%s: want %q in the plan, got %q", name, want, said)
			}
		}
		if rows := ch.OpenRows(); len(rows) != len(c.rows) {
			t.Errorf("%s: open rows %q", name, rows)
		}
		if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("%s: the switch ended %+v (%v)", name, done, done.Refusal)
		}
		pin := upFiles(w)[pinFile]
		for _, want := range c.pin {
			if !strings.Contains(pin, want) {
				t.Errorf("%s: want %s in the pin\n%s", name, want, pin)
			}
		}
		if got := askedRows(t, w); !slices.Equal(got, c.rows) {
			t.Errorf("%s: the lock keeps %+v, want %+v", name, got, c.rows)
		}
		ask := upProject{}.asked(w)
		ask.Today = today
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, ask)
		if err != nil {
			t.Fatalf("%s: check: %v", name, err)
		}
		for _, f := range got.Findings {
			if strings.Contains(f.Msg, "was") && strings.Contains(f.Msg, "gragas's to write") {
				t.Errorf("%s: check finds %s", name, f.Msg)
			}
		}
	}
}

// TestASwitchLeavesAQuestionAboutWordsOpen: a switch to a rulebook that words a
// rule otherwise names the line in its plan and leaves the question open in the
// lock, so check takes the was_words it wrote and lists the question.
// Planted failure: a switch judges a line's value alone.
func TestASwitchLeavesAQuestionAboutWordsOpen(t *testing.T) {
	t.Parallel()
	s := swLimits(t, `{"rule": "std.errors.2", "sentence": "Keep the limit.", "reason": "r"}`, "max-errors", 10, "")
	target := s.target
	s.target = func(files map[string]string) {
		target(files)
		var book map[string]any
		if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil {
			t.Fatal(err)
		}
		for _, r := range book["book"].(map[string]any)["rules"].([]any) {
			if rule := r.(map[string]any); rule["id"] == "std.errors.20" {
				rule["statement"] = "Name the limit otherwise."
			}
		}
		out, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		files["rulebook.json"] = string(out)
	}
	// the release after the target's, which words the rules as it does
	next := s.arrived(t)
	for at, text := range next {
		next[at] = strings.ReplaceAll(text, "2.0.0", "2.1.0")
	}
	s.plant = func(w *porttest.World) { w.SeedFolderRelease(swSource, "v2.1.0", next) }
	w := s.world(t)
	ch := s.change(t, w)
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", out.Refusal)
	}
	const moved = "the rulebook moved std.errors.20's sentence"
	if said := titledLines(out.Plan, project.UpgradeValues); len(said) != 1 || !strings.Contains(said[0], moved) {
		t.Errorf("the plan says %q", said)
	}
	if rows := ch.OpenRows(); len(rows) != 1 || !strings.Contains(rows[0], moved) {
		t.Errorf("open rows %q", rows)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the switch ended %+v (%v)", done, done.Refusal)
	}
	if pin := upFiles(w)[pinFile]; !strings.Contains(pin, `"was_words"`) {
		t.Errorf("the pin has no was_words:\n%s", pin)
	}
	if got := askedRows(t, w); len(got) != 1 || got[0].Rule != "std.errors.20" {
		t.Errorf("the lock keeps %+v", got)
	}
	ask := upProject{}.asked(w)
	ask.Today = today
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, ask)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, "was_words") {
			t.Errorf("check finds %s", f.Msg)
		}
	}
	if !slices.ContainsFunc(got.Exempt, func(l string) bool { return strings.Contains(l, "std.errors.2: the question is open") }) {
		t.Errorf("check lists no open question: %q", got.Exempt)
	}
	up := planned(t, w, upProject{})
	if out, ok := up.Preview(t.Context()); !ok || len(up.OpenRows()) != 1 || !strings.Contains(up.OpenRows()[0], moved) {
		t.Errorf("the next upgrade asks %q (%+v)", up.OpenRows(), out.Refusal)
	}
}
