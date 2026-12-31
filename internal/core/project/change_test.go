package project_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// sized are rules to change: one setting; two settings; none that has a value;
// options alone; one that shares the first one's entry.
func sized() []model.Rule {
	bound := func(key string, value any) model.Binding {
		return model.Binding{Tool: "lint", Key: key, Value: value, Severity: "error"}
	}
	off := bound("off", 3.0)
	off.Severity = model.SeverityOff
	asked := bound("asked", "when")
	asked.Rung = model.MaxRung
	options := bound("words", nil)
	options.Options = map[string]any{"deny": []any{"x"}}
	return []model.Rule{
		{ID: "go.size.1", Aliases: []model.RuleID{"go.old.1"}, Bindings: []model.Binding{bound("max-lines", 300.0), off, asked}},
		{ID: "go.size.2", Bindings: []model.Binding{bound("max-params", 4.0), bound("max-depth", 3.0)}},
		{ID: "go.size.3", Bindings: []model.Binding{bound("bare", nil), off}},
		{ID: "go.size.4", Bindings: []model.Binding{options}},
		{ID: "go.size.5", Bindings: []model.Binding{bound("max-lines", 300.0)}},
	}
}

// TestALineOfChangeNamesOneSetting resolves the lines that say something of the
// release.
func TestALineOfChangeNamesOneSetting(t *testing.T) {
	t.Parallel()
	line := func(rule string, value any, in ...string) model.PinChange {
		return model.PinChange{Rule: rule, Value: value, In: in, Reason: "r"}
	}
	named := line("go.size.2", int64(5))
	named.Tool, named.Key = "lint", "max-depth"
	for name, c := range map[string]struct {
		lines []model.PinChange
		take  []model.Take
		skips []model.Skip
		want  string
	}{
		"a rule with one setting needs no more":        {lines: []model.PinChange{line("go.size.1", int64(400))}, want: "go.size.1 lint max-lines"},
		"an alias names the rule":                      {lines: []model.PinChange{line("go.old.1", int64(400))}, want: "go.size.1 lint max-lines"},
		"tool and key pick one of several":             {lines: []model.PinChange{named}, want: "go.size.2 lint max-depth"},
		"options alone are the value":                  {lines: []model.PinChange{line("go.size.4", map[string]any{})}, want: "go.size.4 lint words"},
		"two folders apart don't meet":                 {lines: []model.PinChange{line("go.size.1", int64(1), "a"), line("go.size.5", int64(2), "ab")}, want: "go.size.1 lint max-lines, go.size.5 lint max-lines"},
		"a rule skipped elsewhere is still changed":    {lines: []model.PinChange{line("go.size.1", int64(1))}, skips: []model.Skip{{Rule: "go.size.1", In: []string{"a"}, Reason: "r"}}, want: "go.size.1 lint max-lines"},
		"an ended skip leaves nothing out":             {lines: []model.PinChange{line("go.size.1", int64(1))}, skips: []model.Skip{{Rule: "go.size.1", Reason: "r", Until: "2026-01-01"}}, want: "go.size.1 lint max-lines"},
		"a rule taken in the line's folder is changed": {lines: []model.PinChange{line("go.size.1", int64(1), "a/b")}, take: []model.Take{{Rule: "go.size.1", In: []string{"a"}}}, want: "go.size.1 lint max-lines"},
	} {
		got, err := project.Changes("pin.json", c.lines, sized(), c.take, c.skips, "2026-12-31")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		said := make([]string, len(got))
		for i, k := range got {
			said[i] = string(k.Rule) + " " + k.Tool + " " + k.Key
		}
		if strings.Join(said, ", ") != c.want {
			t.Errorf("%s: got %q, want %q", name, said, c.want)
		}
	}
}

// TestALineOfChangeIsRefusedByName holds each line to the release.
func TestALineOfChangeIsRefusedByName(t *testing.T) {
	t.Parallel()
	line := func(rule string, value any, in ...string) model.PinChange {
		return model.PinChange{Rule: rule, Value: value, In: in, Reason: "r", Line: 7}
	}
	elsewhere := line("go.size.2", int64(5))
	elsewhere.Tool, elsewhere.Key = "lint", "max-lines"
	one := line("go.size.1", int64(1))
	for name, c := range map[string]struct {
		lines []model.PinChange
		take  []model.Take
		skips []model.Skip
		says  string
	}{
		"a rule with no value to change":       {lines: []model.PinChange{line("go.size.3", int64(1))}, says: "go.size.3 has no value to change"},
		"several settings are listed":          {lines: []model.PinChange{line("go.size.2", int64(1))}, says: "tool and key too: lint max-depth, lint max-params"},
		"a setting the rule lacks":             {lines: []model.PinChange{elsewhere}, says: "go.size.2 has no setting lint max-lines"},
		"a value of another kind":              {lines: []model.PinChange{line("go.size.1", "400")}, says: "is a number, and the line gives a string"},
		"a rule skipped in the whole project":  {lines: []model.PinChange{one}, skips: []model.Skip{{Rule: "go.size.1", Reason: "r"}}, says: "go.size.1 is left out of the project"},
		"a rule skipped in the line's folder":  {lines: []model.PinChange{line("go.size.1", int64(1), "b", "a/x")}, skips: []model.Skip{{Rule: "go.size.1", In: []string{"a"}, Reason: "r"}}, says: "left out of a/x"},
		"a rule the take doesn't name":         {lines: []model.PinChange{one}, take: []model.Take{{Rule: "go.size.2"}}, says: "left out of the project"},
		"a rule taken elsewhere":               {lines: []model.PinChange{line("go.size.1", int64(1), "b")}, take: []model.Take{{Rule: "go.size.1", In: []string{"a"}}}, says: "left out of b"},
		"two lines for the whole project meet": {lines: []model.PinChange{one, one}, says: "and line 7 give lint max-lines"},
		"the whole project meets a folder":     {lines: []model.PinChange{one, line("go.size.1", int64(2), "a")}, says: "in the same folder"},
		"a folder meets one below it":          {lines: []model.PinChange{line("go.size.1", int64(1), "a/b"), line("go.size.1", int64(2), "a")}, says: "in the same folder"},
		"a folder meets one above it":          {lines: []model.PinChange{line("go.size.1", int64(1), "a"), line("go.size.1", int64(2), "a/b")}, says: "in the same folder"},
		"two rules of one entry meet":          {lines: []model.PinChange{one, line("go.size.5", int64(2))}, says: "in the same folder"},
		"an alias and the id meet":             {lines: []model.PinChange{one, line("go.old.1", int64(2))}, says: "in the same folder"},
	} {
		_, err := project.Changes("pin.json", c.lines, sized(), c.take, c.skips, "2026-12-31")
		if err == nil || !strings.HasPrefix(err.Error(), "pin.json:7: ") || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal at line 7 saying %q, got %v", name, c.says, err)
		}
	}
}

// TestAValueFitsEveryTargetOfItsSetting: a rule that gives one key values of
// different kinds for two targets takes no line, and skip is the way out.
// Planted failure: the line's value is held to the first target's kind alone.
func TestAValueFitsEveryTargetOfItsSetting(t *testing.T) {
	t.Parallel()
	for name, second := range map[string]any{"a number first": "x", "a word first": 1.0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first, line := any(2.0), any(int64(3))
			if second == 1.0 {
				first, line = "y", "z"
			}
			rules := []model.Rule{{ID: "go.size.1", Bindings: []model.Binding{
				{Tool: "lint", Target: model.TargetSource, Key: "a", Value: first, Severity: "error"},
				{Tool: "lint", Target: model.TargetConfig, Key: "a", Value: second, Severity: "error"},
			}}}
			_, err := project.Changes("pin.json", []model.PinChange{{Rule: "go.size.1", Value: line, Reason: "r"}}, rules, nil, nil, "2026-12-31")
			if err == nil || !strings.Contains(err.Error(), "values of different kinds") || !strings.Contains(err.Error(), "line of skip") {
				t.Errorf("want a refusal pointing to skip, got %v", err)
			}
		})
	}
}

// TestALineCountsForEveryRuleOfItsSetting: a rule that shares the named rule's
// setting is changed with it, and no other.
// Planted failure: the line counts for the rule it names alone.
func TestALineCountsForEveryRuleOfItsSetting(t *testing.T) {
	t.Parallel()
	changes, err := project.Changes("pin.json", []model.PinChange{{Rule: "go.size.1", Value: int64(5), Reason: "r"}}, sized(), nil, nil, "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	got := project.ChangedRules(changes, sized())
	if len(got) != 2 || len(got["go.size.1"]) != 1 || len(got["go.size.5"]) != 1 {
		t.Errorf("changed %v, want go.size.1 and go.size.5", got)
	}
}

// TestALineFollowsItsRule: a line of change whose rule the release renumbered
// is re-keyed, one whose rule it retired is said, and neither refuses the pin.
// Planted failure: Changes refuses a rule the release lacks.
func TestALineFollowsItsRule(t *testing.T) {
	t.Parallel()
	old := sized()
	now := sized()
	now[0].ID, now[0].Aliases = "go.new.1", []model.RuleID{"go.size.1", "go.old.1"}
	now[1].Status = model.Retired
	lines := []model.PinChange{
		{Rule: "go.size.1", Value: int64(1)}, {Rule: "go.size.2", Value: int64(2)}, {Rule: "go.size.9", Value: int64(3)},
	}
	moves := project.ChangeMoves(lines, old, now, "2.0.0")
	said := make([]string, len(moves))
	for i, m := range moves {
		said[i] = fmt.Sprintf("%d %s %s", m.At, m.Line.Rule, m.To)
	}
	if got, want := strings.Join(said, ", "), "0 go.size.1 go.new.1, 1 go.size.2 "; got != want {
		t.Errorf("moves %q, want %q", got, want)
	}
	got, err := project.Changes("pin.json", lines, now, nil, nil, "2026-12-31")
	if err != nil || len(got) != 1 || got[0].Rule != "go.new.1" {
		t.Errorf("want the renumbered line alone to bind, got %v %v", got, err)
	}
}
