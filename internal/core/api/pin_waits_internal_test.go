package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnEntryThatWaitsIsBuiltAsItWas: a stricter value and severity stay as
// the lock has them in force, the value that waits is handed over in shown where
// the entry has no options beside it, a part the release left as it was stays as
// the build narrowed it, and a key a rule did not bind is not built.
func TestAnEntryThatWaitsIsBuiltAsItWas(t *testing.T) {
	t.Parallel()
	severe, warning := plugin.SeverityError, plugin.SeverityWarning
	val := func(v any) canon.Value {
		c, err := link.Canon(v)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	entry := func(key string, rules ...string) plugin.BuildEntry {
		return plugin.BuildEntry{Key: key, Target: "source", Severity: &severe, Value: val(9.0), Options: val(map[string]any{"narrowed": true}), Rules: rules}
	}
	opts := map[string]any{"narrowed": false}
	waits := []model.LockWait{
		{Rule: "go/a", Tool: "lint", Target: "source", Key: "max", Waiting: model.LockSetting{Severity: model.SeverityError, Value: 9.0, Options: opts},
			Held: &model.LockSetting{Severity: model.SeverityWarning, Value: 10.0, Options: opts}},
		{Rule: "go/b", Tool: "lint", Target: "source", Key: "added", Waiting: model.LockSetting{Severity: model.SeverityError},
			Held: &model.LockSetting{Severity: model.SeverityOff}},
		{Rule: "go/c", Tool: "lint", Target: "source", Key: "max2", Waiting: model.LockSetting{Severity: model.SeverityError, Value: 9.0},
			Held: &model.LockSetting{Severity: model.SeverityError, Value: 10.0}},
	}
	in := []plugin.BuildPackage{
		{Folder: "", Entries: []plugin.BuildEntry{entry("max", "go/a"), entry("added", "go/b"), entry("added", "go/b", "go/other"), entry("max2", "go/c")}},
		{Folder: "web", Entries: []plugin.BuildEntry{entry("max", "go/a")}},
	}
	out, shown, err := heldBack(waits, nil, nil, nil, "lint", in)
	if err != nil {
		t.Fatal(err)
	}
	held := entry("max", "go/a")
	held.Severity, held.Value = &warning, val(10.0)
	held2 := entry("max2", "go/c")
	held2.Value = val(10.0)
	want := []plugin.BuildPackage{
		{Folder: "", Entries: []plugin.BuildEntry{held, entry("added", "go/other"), held2}},
		{Folder: "web", Entries: []plugin.BuildEntry{held}},
	}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("packages %+v\nwant %+v", out, want)
	}
	wantShown := []plugin.RuleChange{
		{Rule: "go/c", Key: "max2", Target: "source", Value: val(9.0), Folders: []string{}},
	}
	if !reflect.DeepEqual(shown, wantShown) {
		t.Errorf("shown %+v\nwant %+v", shown, wantShown)
	}
	if len(in[0].Entries) != 4 || !reflect.DeepEqual(in[0].Entries[0].Value, val(9.0)) {
		t.Errorf("the packages given were changed: %+v", in)
	}
}

// TestAnEntryOfSeveralRulesIsHeldOnlyWhereEachWaits: a rule that did not bind
// the key is taken out of the entry, and a value in force stays only where each
// rule left waits, so a raised rule is in force and no rule that waits is built
// at full strength. A rule left out of the project counts for nothing.
func TestAnEntryOfSeveralRulesIsHeldOnlyWhereEachWaits(t *testing.T) {
	t.Parallel()
	entry := func(value float64, rules ...string) plugin.BuildEntry {
		v, err := link.Canon(value)
		if err != nil {
			t.Fatal(err)
		}
		severe := plugin.SeverityError
		return plugin.BuildEntry{Key: "max", Target: "source", Severity: &severe, Value: v, Rules: rules}
	}
	row := func(rule model.RuleID, held *model.LockSetting) model.LockWait {
		return model.LockWait{Rule: rule, Tool: "lint", Target: "source", Key: "max",
			Waiting: model.LockSetting{Severity: model.SeverityError, Value: 9.0}, Held: held}
	}
	ten := &model.LockSetting{Severity: model.SeverityError, Value: 10.0}
	off := &model.LockSetting{Severity: model.SeverityOff}
	for name, c := range map[string]struct {
		waits []model.LockWait
		aside []model.RuleID
		want  []plugin.BuildEntry
	}{
		"one of two was raised": {waits: []model.LockWait{row("go/a", ten)}, want: []plugin.BuildEntry{entry(9, "go/a", "go/b")}},
		"both wait":             {waits: []model.LockWait{row("go/a", ten), row("go/b", ten)}, want: []plugin.BuildEntry{entry(10, "go/a", "go/b")}},
		"one did not bind it":   {waits: []model.LockWait{row("go/a", off), row("go/b", nil)}, want: []plugin.BuildEntry{entry(9, "go/b")}},
		"none bound it":         {waits: []model.LockWait{row("go/a", off), row("go/b", off)}, want: []plugin.BuildEntry{}},
		"the other is left out": {waits: []model.LockWait{row("go/a", ten)}, aside: []model.RuleID{"go/b"}, want: []plugin.BuildEntry{entry(10, "go/a", "go/b")}},
	} {
		aside := map[model.RuleID]bool{}
		for _, id := range c.aside {
			aside[id] = true
		}
		out, _, err := heldBack(c.waits, nil, aside, nil, "lint", []plugin.BuildPackage{{Entries: []plugin.BuildEntry{entry(9, "go/a", "go/b")}}})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(out[0].Entries, c.want) {
			t.Errorf("%s: %+v, want %+v", name, out[0].Entries, c.want)
		}
	}
}

// TestAnEntryKeepsWhatAnOwnRuleSets: an own rule's severity, value and members
// stay over what is held in force, also where the release moves to the same, and
// a release's rule that did not bind the key adds nothing to an own rule's.
// Risk: an upgrade that turns a project's own rule off with nothing said.
func TestAnEntryKeepsWhatAnOwnRuleSets(t *testing.T) {
	t.Parallel()
	val := func(v any) canon.Value {
		c, err := link.Canon(v)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	banned := func(names ...string) map[string]any {
		out := map[string]any{}
		for _, n := range names {
			out[n] = "why"
		}
		return map[string]any{"banned": out}
	}
	entry := func(severity plugin.Severity, value any, options map[string]any, rules ...string) plugin.BuildEntry {
		e := plugin.BuildEntry{Key: "k", Target: "source", Severity: &severity, Rules: rules}
		if value != nil {
			e.Value = val(value)
		}
		if options != nil {
			e.Options = val(options)
		}
		return e
	}
	setting := func(severity model.Severity, value any, options map[string]any) model.LockSetting {
		return model.LockSetting{Severity: severity, Value: value, Options: options}
	}
	row := func(held, next model.LockSetting) []model.LockWait {
		return []model.LockWait{{Rule: "go/a", Tool: "lint", Target: "source", Key: "k", Waiting: next, Held: &held}}
	}
	bound := func(severity model.Severity, value any, options map[string]any) model.Binding {
		return model.Binding{Tool: "lint", Target: "source", Key: "k", Severity: severity, Value: value, Options: options}
	}
	adds := func(b model.Binding) model.Binding {
		b.MembersAdd = []string{"banned"}
		return b
	}
	onTrial := func(e plugin.BuildEntry) plugin.BuildEntry {
		e.Trial = true
		return e
	}
	ignores := func(globs ...any) map[string]any { return map[string]any{"ignores": globs} }
	allow := func(names ...string) map[string]any { return map[string]any{"allow": banned(names...)["banned"]} }
	trial := map[model.RuleID]bool{"acme.a": true}
	for name, c := range map[string]struct {
		waits    []model.LockWait
		mine     model.Binding
		onTrial  map[model.RuleID]bool
		in, want plugin.BuildEntry
	}{
		"a list the own rule keeps shorter": {
			waits: row(setting("error", nil, ignores("gen/**", "old/**")), setting("error", nil, ignores("gen/**"))),
			mine:  bound("error", nil, ignores("gen/**")),
			in:    entry("error", nil, ignores("gen/**"), "go/a", "acme.a"),
			want:  entry("error", nil, ignores("gen/**"), "go/a", "acme.a"),
		},
		"a list value the own rule keeps shorter": {
			waits: row(setting("error", []any{"a", "b"}, nil), setting("error", []any{"a"}, nil)),
			mine:  bound("error", []any{"a"}, nil),
			in:    entry("error", []any{"a"}, nil, "go/a", "acme.a"),
			want:  entry("error", []any{"a"}, nil, "go/a", "acme.a"),
		},
		"an option the own rule does not set": {
			waits: row(setting("error", nil, map[string]any{"max": 9.0, "ignoreTests": true}), setting("error", nil, map[string]any{"max": 9.0})),
			mine:  bound("error", nil, map[string]any{"max": 9.0}),
			in:    entry("error", nil, map[string]any{"max": 9.0}, "go/a", "acme.a"),
			want:  entry("error", nil, map[string]any{"max": 9.0}, "go/a", "acme.a"),
		},
		"an object whose members do not only add": {
			waits: row(setting("error", nil, allow("a", "b")), setting("error", nil, allow("a"))),
			mine:  bound("error", nil, allow("a")),
			in:    entry("error", nil, allow("a"), "go/a", "acme.a"),
			want:  entry("error", nil, allow("a"), "go/a", "acme.a"),
		},
		"a trial rule that would tighten an active one": {
			waits:   row(setting("error", 12.0, nil), setting("error", 9.0, nil)),
			mine:    bound("error", 9.0, nil),
			onTrial: trial,
			in:      entry("error", 9.0, nil, "go/a", "acme.a"),
			want:    entry("error", 12.0, nil, "go/a", "acme.a"),
		},
		"a trial rule that would loosen an active one": {
			waits:   row(setting("error", 9.0, nil), setting("error", 12.0, nil)),
			mine:    bound("error", 12.0, nil),
			onTrial: trial,
			in:      entry("error", 12.0, nil, "go/a", "acme.a"),
			want:    entry("error", 9.0, nil, "go/a", "acme.a"),
		},
		"a trial rule left alone at its key": {
			waits:   row(setting(model.SeverityOff, nil, nil), setting("error", nil, banned("os"))),
			mine:    adds(bound("warning", nil, banned("log"))),
			onTrial: trial,
			in:      entry("error", nil, banned("log", "os"), "go/a", "acme.a"),
			want:    onTrial(entry("warning", nil, banned("log"), "acme.a")),
		},
		"a ban the release adds too": {
			waits: row(setting("error", nil, banned("fmt")), setting("error", nil, banned("fmt", "os"))),
			mine:  adds(bound("error", nil, banned("log", "os"))),
			in:    entry("error", nil, banned("fmt", "log", "os"), "go/a", "acme.a"),
			want:  entry("error", nil, banned("fmt", "log", "os"), "go/a", "acme.a"),
		},
		"an object the own rule empties": {
			waits: row(setting("error", nil, banned("os")), setting("error", nil, banned())),
			mine:  adds(bound("error", nil, banned())),
			in:    entry("error", nil, banned(), "go/a", "acme.a"),
			want:  entry("error", nil, banned(), "go/a", "acme.a"),
		},
		"a value the release moves to": {
			waits: row(setting("error", 12.0, nil), setting("error", 9.0, nil)),
			mine:  bound("error", 9.0, nil),
			in:    entry("error", 9.0, nil, "go/a", "acme.a"),
			want:  entry("error", 9.0, nil, "go/a", "acme.a"),
		},
		"a severity the release moves to": {
			waits: row(setting("warning", nil, nil), setting("error", nil, nil)),
			mine:  bound("error", nil, nil),
			in:    entry("error", nil, nil, "go/a", "acme.a"),
			want:  entry("error", nil, nil, "go/a", "acme.a"),
		},
		"a key the release's rule did not bind": {
			waits: row(setting(model.SeverityOff, nil, nil), setting("error", nil, banned("os"))),
			mine:  adds(bound("warning", nil, banned("log"))),
			in:    entry("error", nil, banned("log", "os"), "go/a", "acme.a"),
			want:  entry("warning", nil, banned("log"), "acme.a"),
		},
	} {
		own := map[model.RuleID][]model.Binding{"acme.a": {c.mine}}
		out, _, err := heldBack(c.waits, own, nil, c.onTrial, "lint", []plugin.BuildPackage{{Entries: []plugin.BuildEntry{c.in}}})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(out[0].Entries, []plugin.BuildEntry{c.want}) {
			t.Errorf("%s: %+v, want %+v", name, out[0].Entries, c.want)
		}
	}
}
