package coreapi

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAHeldValueFollowsAPlaceThePinMoves: a row of a place-filled entry holds
// the options as the release writes them, and each build fills them with the
// pin's places of that day. Risk: a place renamed after an upgrade leaves the
// held rule looking where no code is.
func TestAHeldValueFollowsAPlaceThePinMoves(t *testing.T) {
	t.Parallel()
	fills := map[string]any{"/in": "src"}
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "src", Shape: "paths", Example: `["src/**"]`}}},
		Rules: []model.Rule{{ID: "go/a", Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: "max", Options: map[string]any{"n": 1.0, "in": nil}, Fills: fills}}},
			{ID: "go/b", Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: "max"}}}},
	}
	filled := filledOf(book, link.Entry{Binding: book.Rules[0].Bindings[0], Rules: []model.RuleID{"go/a"}})
	if len(filled) != 1 || filled[0].Fills == nil {
		t.Fatalf("the row keeps %+v", filled)
	}
	if got := filledOf(book, link.Entry{Binding: book.Rules[1].Bindings[0], Rules: []model.RuleID{"go/b"}}); got != nil {
		t.Errorf("an entry no place fills keeps %+v", got)
	}
	// the row as an upgrade wrote it, the pin's place then at src/**
	old := model.LockSetting{Severity: model.SeverityError, Options: map[string]any{"n": 1.0, "in": []any{"src/**"}}, Filled: filled}
	rows := []model.LockWait{{Rule: "go/a", Tool: "lint", Target: "source", Key: "max", Held: &old, Waiting: old}}
	got := refilled(rows, book, map[string]any{"src": []any{"lib/**"}})
	want := map[string]any{"n": 1.0, "in": []any{"lib/**"}}
	if !reflect.DeepEqual(got[0].Held.Options, want) || !reflect.DeepEqual(got[0].Waiting.Options, want) {
		t.Errorf("held %v, waiting %v, want %v", got[0].Held.Options, got[0].Waiting.Options, want)
	}
	if !reflect.DeepEqual(rows[0].Held.Options, old.Options) {
		t.Error("the lock's own row was changed")
	}
}

// TestARowFollowsItsRulesNewName: a row is looked up under the id the release
// gives its rule now. Risk: a renamed rule's row, as upgrade moved it, is
// taken for one written by hand.
func TestARowFollowsItsRulesNewName(t *testing.T) {
	t.Parallel()
	rows := []model.LockWait{{Rule: "go.a.1"}, {Rule: "go.a.2"}}
	got := renamedRows(rows, map[model.RuleID][]model.RuleID{"go.a.1": {"go.b.1"}}, nil, nil, nil)
	if got[0].Rule != "go.b.1" || got[1].Rule != "go.a.2" || rows[0].Rule != "go.a.1" {
		t.Errorf("got %+v from %+v", got, rows)
	}
}

// TestARowStandsOnlyWhereEveryRuleThatBecameItsRuleWaited: of rules that
// become one, a row stands where each that bound its entry waited, once, and
// none goes to a rule a rulebook that arrives has. Risk: a rule in force falls
// to report.
func TestARowStandsOnlyWhereEveryRuleThatBecameItsRuleWaited(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, book string, key string) model.Rule {
		return model.Rule{ID: id, Books: []string{book}, Bindings: []model.Binding{{Tool: "t", Target: "source", Key: key}}}
	}
	row := func(id model.RuleID) model.LockWait {
		return model.LockWait{Rule: id, Tool: "t", Target: "source", Key: "k"}
	}
	one := map[model.RuleID][]model.RuleID{"second:go.a.1": {"go.a.1"}}
	both := []model.Rule{rule("go.a.1", "first", "k"), rule("second:go.a.1", "second", "k")}
	merged := []model.Rule{{ID: "go.a.1", Books: []string{"first", "second"}}}
	for name, c := range map[string]struct {
		rows     []model.LockWait
		old, now []model.Rule
		want     int
		off      bool // the row holds its entry off
	}{
		"one waits, one is in force":       {rows: []model.LockWait{row("second:go.a.1")}, old: both, now: merged},
		"both wait":                        {rows: []model.LockWait{row("go.a.1"), row("second:go.a.1")}, old: both, now: merged, want: 1},
		"only the waiting one has the key": {rows: []model.LockWait{row("second:go.a.1")}, old: []model.Rule{rule("go.a.1", "first", "other"), both[1]}, now: merged, want: 1, off: true},
		"a rulebook that arrives has it":   {rows: []model.LockWait{row("second:go.a.1")}, old: both[1:], now: []model.Rule{{ID: "go.a.1", Books: []string{"third", "second"}}}},
	} {
		got := renamedRows(c.rows, one, c.old, c.old, arrivedRules(c.old, c.now))
		if len(got) != c.want {
			t.Errorf("%s: rows %+v, want %d", name, got, c.want)
		}
		if len(got) == 1 && (got[0].Held != nil && got[0].Held.Severity == model.SeverityOff) != c.off {
			t.Errorf("%s: the row holds %+v, off wanted: %t", name, got[0].Held, c.off)
		}
	}
}

// TestAMoveLeavesInForceWhatTwoRulesThatBecomeOneHad: two rules that become
// one, each in force, waiting as new, holding a value, holding off or not
// followed by the project, the
// entry k bound by the one, the other or both, their rows in either order:
// after a move that changes no setting each entry is in force as before and the
// rule is one that waits only where both were new. Where the two had k in force
// two ways the move is refused. A rule the project does not follow had nothing
// in force. Risk: a rule in force falls quiet with no
// person's yes.
func TestAMoveLeavesInForceWhatTwoRulesThatBecomeOneHad(t *testing.T) {
	t.Parallel()
	release := model.LockSetting{Severity: model.SeverityError, Value: int64(10)}
	states := map[string]struct {
		row  bool
		held *model.LockSetting
		left bool
	}{
		"in force":              {},
		"not followed":          {left: true},
		"not followed, a value": {row: true, held: &model.LockSetting{Severity: model.SeverityError, Value: int64(9)}, left: true},
		"not followed, off":     {row: true, held: &model.LockSetting{Severity: model.SeverityOff}, left: true},
		"new":                   {row: true},
		"a value":               {row: true, held: &model.LockSetting{Severity: model.SeverityError, Value: int64(9)}},
		"off":                   {row: true, held: &model.LockSetting{Severity: model.SeverityOff}},
	}
	renamed := map[model.RuleID][]model.RuleID{"second:go.a.1": {"go.a.1"}}
	now := []model.Rule{{ID: "go.a.1", Books: []string{"first", "second"}}}
	entry := func(key string) project.WaitEntry {
		return project.WaitEntry{Rule: "go.a.1", Tool: "t", Target: "source", Key: key}
	}
	unbuilt := func(state string) bool { return state == "new" || strings.HasPrefix(state, "not followed") }
	for a, one := range states {
		for b, other := range states {
			for bound, keys := range map[string][2][]string{"the one": {{"k", "a"}, {"b"}}, "the other": {{"a"}, {"k", "b"}}, "both": {{"k", "a"}, {"k", "b"}}} {
				for _, reversed := range []bool{false, true} {
					name := fmt.Sprintf("%s and %s, k bound by %s, reversed %t", a, b, bound, reversed)
					var old, followed []model.Rule
					var rows []model.LockWait
					before, was := map[string][]any{}, map[project.WaitEntry]model.LockSetting{}
					for i, r := range []model.Rule{{ID: "go.a.1", Books: []string{"first"}}, {ID: "second:go.a.1", Books: []string{"second"}}} {
						state := one
						if i == 1 {
							state = other
						}
						for _, key := range keys[i] {
							r.Bindings = append(r.Bindings, model.Binding{Tool: "t", Target: "source", Key: key})
							if state.left {
								if state.row {
									rows = append(rows, model.LockWait{Rule: r.ID, Tool: "t", Target: "source", Key: key, Held: state.held, Waiting: release})
								}
								continue
							}
							was[entry(key)] = release
							switch {
							case !state.row:
								before[key] = append(before[key], release.Value)
							case state.held != nil && state.held.Severity != model.SeverityOff:
								before[key] = append(before[key], state.held.Value)
							}
							if state.row {
								rows = append(rows, model.LockWait{Rule: r.ID, Tool: "t", Target: "source", Key: key, Held: state.held, Waiting: release})
							}
						}
						old = append(old, r)
						if !state.left {
							followed = append(followed, r)
						}
					}
					afterwards := map[project.WaitEntry]model.LockSetting{}
					for _, key := range slices.Concat(keys[0], keys[1]) {
						afterwards[entry(key)] = release
					}
					came := arrivedRules(old, now)
					if reversed {
						slices.Reverse(rows)
					}
					apart := len(before["k"]) == 2 && before["k"][0] != before["k"][1]
					if err := inForceApart(rows, renamed, followed, came, was); (err != nil) != apart {
						t.Errorf("%s: refused with %v, want refused: %t", name, err, apart)
					}
					if apart {
						continue
					}
					next := project.NextWaits(renamedRows(rows, renamed, old, followed, came), was, afterwards,
						func(project.WaitEntry, model.LockSetting, model.LockSetting) (bool, bool) { return false, false }, "2026-01-01")
					after := map[project.WaitEntry]model.LockWait{}
					for _, w := range next {
						after[waitEntryOf(w)] = w
					}
					for e := range afterwards {
						got := release.Value
						if w, waits := after[e]; waits {
							got = nil
							if w.Held != nil {
								got = w.Held.Value
							}
						}
						var want any
						if len(before[e.Key]) > 0 {
							want = before[e.Key][0]
						}
						if got != want {
							t.Errorf("%s: %s is in force at %v, was %v", name, e.Key, got, want)
						}
					}
					if waits, want := len(project.WaitingLevels(nil, next, "2026-01-01")) > 0, unbuilt(a) && unbuilt(b); waits != want {
						t.Errorf("%s: the rule waits: %t, want %t: %+v", name, waits, want, next)
					}
				}
			}
		}
	}
}
