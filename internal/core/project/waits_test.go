package project_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestANewRuleWaitsAtTheLevelOfNew: a rule that was not in force waits at
// report, or as a line for new says, until a line names the rule itself; a
// rule with a value in force is left to the lines as they stand.
func TestANewRuleWaitsAtTheLevelOfNew(t *testing.T) {
	t.Parallel()
	const day = "2026-12-30"
	waits := []model.LockWait{
		{Rule: "go/new", Key: "a"},
		{Rule: "go/new", Key: "b"},
		{Rule: "go/named", Key: "a"},
		{Rule: "go/stricter", Key: "a", Held: &model.LockSetting{Severity: model.SeverityError}},
		// a key it did not bind, beside one it did
		{Rule: "go/stricter", Key: "b"},
	}
	all := model.PinLevel{For: model.LevelForAll, Is: model.LoudError}
	named := model.PinLevel{For: "rule:go/named", Is: model.LoudError}
	forNew := model.PinLevel{For: model.LevelForNew, Is: model.LoudWarn, In: []string{"web"}}
	// a line of the rule itself that covers some folders says nothing of the others
	there := model.PinLevel{For: "rule:go/new", Is: model.LoudError, In: []string{"api"}}
	got := project.WaitingLevels([]model.PinLevel{all, named, forNew, there}, waits, day)
	want := []model.PinLevel{all, named, forNew, there,
		{For: "rule:go/new", Is: model.LoudReport, Waiting: true},
		{For: "rule:go/new", Is: model.LoudWarn, In: []string{"web"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if k, _ := project.LevelAt(got, model.Rule{ID: "go/new"}, day, ""); k.Is != model.LoudReport {
		t.Errorf("a new rule at the root is at %q, want %q", k.Is, model.LoudReport)
	}
	for at, is := range map[string]model.Loudness{"web/app": model.LoudWarn, "api": model.LoudError} {
		if k, _ := project.LevelAt(got, model.Rule{ID: "go/new"}, day, at); k.Is != is {
			t.Errorf("a new rule at %q is at %q, want %q", at, k.Is, is)
		}
	}
}

// TestWhatASecondFileCanCarry: the release's value or options, where one of
// them alone takes the place of what is in force and finds more.
func TestWhatASecondFileCanCarry(t *testing.T) {
	t.Parallel()
	set := func(value any, options map[string]any) model.LockSetting {
		return model.LockSetting{Severity: model.SeverityError, Value: value, Options: options}
	}
	opts := func(n float64) map[string]any { return map[string]any{"n": n} }
	wait := func(held, next model.LockSetting) model.LockWait {
		return model.LockWait{Held: &held, Waiting: next}
	}
	looser := wait(set(9.0, nil), set(10.0, nil))
	looser.Looser = true
	warning := set(9.0, nil)
	warning.Severity = model.SeverityWarning
	for name, c := range map[string]struct {
		w    model.LockWait
		want any
	}{
		"a value":           {wait(set(10.0, nil), set(9.0, nil)), 9.0},
		"a value set":       {wait(set(nil, nil), set(9.0, nil)), 9.0},
		"options":           {wait(set(nil, opts(2)), set(nil, opts(1))), opts(1)},
		"looser":            {looser, nil},
		"a severity alone":  {wait(warning, set(9.0, nil)), nil},
		"value and options": {wait(set(10.0, opts(1)), set(9.0, opts(1))), nil},
		"a new key":         {wait(model.LockSetting{Severity: model.SeverityOff}, set(9.0, nil)), nil},
		"a new rule":        {model.LockWait{Waiting: set(9.0, nil)}, nil},
	} {
		got, ok := project.ShownValue(c.w)
		if ok != (c.want != nil) || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v %v, want %v", name, got, ok, c.want)
		}
	}
}

// TestAMoveWritesWhatWaits: a new rule, a changed entry and a key a rule did
// not bind wait, and a key a rule that waits as new gains waits as new too; an
// entry as it was does not; a row that stands keeps what is
// in force and its day; and it ends where the release is back at that, or
// holds the entry no more.
func TestAMoveWritesWhatWaits(t *testing.T) {
	t.Parallel()
	at := func(rule, key string) project.WaitEntry {
		return project.WaitEntry{Rule: model.RuleID(rule), Tool: "lint", Target: model.TargetSource, Key: key}
	}
	set := func(v float64) model.LockSetting {
		return model.LockSetting{Severity: model.SeverityError, Value: v}
	}
	row := func(rule, key, since string, held *model.LockSetting, next float64) model.LockWait {
		return model.LockWait{Rule: model.RuleID(rule), Tool: "lint", Target: model.TargetSource, Key: key, Since: since, Held: held, Waiting: set(next)}
	}
	held := func(v float64) *model.LockSetting { s := set(v); return &s }
	off := &model.LockSetting{Severity: model.SeverityOff}
	standing := []model.LockWait{
		row("go/back", "a", "2026-01-01", held(5), 4),
		row("go/gone", "a", "2026-01-01", held(5), 4),
		row("go/stands", "a", "2026-01-01", held(5), 4),
		row("go/stillnew", "a", "2026-01-01", nil, 4),
	}
	was := map[project.WaitEntry]model.LockSetting{
		at("go/back", "a"): set(4), at("go/stands", "a"): set(4), at("go/stillnew", "a"): set(4), at("go/unranked", "a"): set(1),
		at("go/same", "a"): set(1), at("go/stricter", "a"): set(9), at("go/looser", "a"): set(9), at("go/keyed", "a"): set(1),
	}
	now := map[project.WaitEntry]model.LockSetting{
		at("go/back", "a"): set(5), at("go/stands", "a"): set(3), at("go/stillnew", "a"): set(3), at("go/stillnew", "b"): set(6),
		at("go/same", "a"): set(1), at("go/stricter", "a"): set(8), at("go/looser", "a"): set(10),
		at("go/keyed", "a"): set(1), at("go/keyed", "b"): set(2), at("go/new", "a"): set(7), at("go/unranked", "a"): set(2),
	}
	order := func(e project.WaitEntry, held, next model.LockSetting) (looser, changed bool) {
		if e.Rule == "go/unranked" {
			return false, true
		}
		return next.Value.(float64) > held.Value.(float64), false
	}
	got := project.NextWaits(standing, was, now, order, "2026-12-30")
	unranked := row("go/unranked", "a", "2026-12-30", held(1), 2)
	unranked.Changed = true
	wider := row("go/looser", "a", "2026-12-30", held(9), 10)
	wider.Looser = true
	want := []model.LockWait{
		row("go/keyed", "b", "2026-12-30", off, 2),
		wider,
		row("go/new", "a", "2026-12-30", nil, 7),
		row("go/stands", "a", "2026-01-01", held(5), 3),
		row("go/stillnew", "a", "2026-01-01", nil, 3),
		row("go/stillnew", "b", "2026-12-30", nil, 6),
		row("go/stricter", "a", "2026-12-30", held(9), 8),
		unranked,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// TestAWaitIsSaidWithBothValues: a new, a stricter and a looser rule are each
// said with what is in force and what waits, and where no second file carries
// it, that too.
func TestAWaitIsSaidWithBothValues(t *testing.T) {
	t.Parallel()
	set := func(severity model.Severity, value any) model.LockSetting {
		return model.LockSetting{Severity: severity, Value: value}
	}
	row := func(held *model.LockSetting, next model.LockSetting, looser bool) model.LockWait {
		return model.LockWait{Rule: "go/a", Tool: "lint", Key: "max", Held: held, Waiting: next, Looser: looser}
	}
	ten, warn, off := set("error", 10.0), set("warning", 9.0), set("off", nil)
	for want, w := range map[string]model.LockWait{
		"new: go/a (lint max) waits; the release holds it at error 9":                            row(nil, set("error", 9.0), false),
		"stricter: go/a (lint max) stays at error 10; error 9 waits":                             row(&ten, set("error", 9.0), false),
		"looser: go/a (lint max) stays at error 10; error 11 waits":                              row(&ten, set("error", 11.0), true),
		"stricter: go/a (lint max) stays at warning 9; error 9 waits; no second file carries it": row(&warn, set("error", 9.0), false),
		`new: go/a (lint max) is not built; error {"n":1} waits; no second file carries it`:      row(&off, set("error", map[string]any{"n": 1}), false),
	} {
		if got := project.WaitLine(w); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	// a pair nobody compared is called neither, in the row and as raise takes it
	changed, looser := row(&ten, set("error", 11.0), false), row(&ten, set("error", 11.0), true)
	changed.Changed = true
	for want, got := range map[string]string{
		"changed: go/a (lint max) stays at error 10; error 11 waits":   project.WaitLine(changed),
		"go/a (lint max): from error 10 to error 11, which is changed": project.RaisedLine(changed),
		"go/a (lint max): from error 10 to error 11, which is looser":  project.RaisedLine(looser),
	} {
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
