package coreapi

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// heldSays is what a rulebook on the base company is told of lines, "" where
// they pass. The base locks go.a.1, a must rule the stand-in tool holds with a
// number, and not go.b.1; edit says what else it holds.
func heldSays(t *testing.T, lines project.BaseLines, edit func(*model.Book)) string {
	t.Helper()
	rule := func(id string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: model.Must,
			Tags:     []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".errors"}},
			Bindings: []model.Binding{{Tool: "standin", Key: id, Value: int64(10), Severity: model.SeverityError}}}
	}
	base := model.Book{Rules: []model.Rule{rule("go.a.1"), rule("go.b.1")}, Identity: model.RulebookIdentity{Name: "company", Lock: []string{"go.a.1"}}}
	if edit != nil {
		edit(&base)
	}
	w := porttest.NewWorld(t)
	root := w.Seed("rulebook", nil)
	p := porttest.NewStandinPlugin()
	w.PluginsOf().Install(string(root), model.PluginRef{Name: p.Facts.Name, Version: p.Facts.Version}, p)
	found, err := linesHeldToBase(context.Background(), baseLocked{plugins: w.Ports().Plugins, root: root, file: "rulebook.json", lines: lines, name: "company", base: base})
	if err != nil {
		t.Fatal(err)
	}
	if refused := refusedBroken(found); refused != nil {
		return refused.Error()
	}
	return ""
}

// TestARulebookIsHeldToItsBasesLockAsAProjectIs: each line of skip, change,
// level or take that goes round a rule the base locks is refused, no line of
// allow lets the rulebook off, and a value the plugin ranks as strict passes.
//
// Risk: a rulebook on the base drops a locked rule, and every project on it is
// let off with no line saying so.
func TestARulebookIsHeldToItsBasesLockAsAProjectIs(t *testing.T) {
	t.Parallel()
	const head = "go.a.1 is locked by the rulebook company, and "
	skip := func(s model.Skip) project.BaseLines {
		s.Reason, s.Line = "r", 4
		return project.BaseLines{Skips: []model.Skip{s}}
	}
	level := func(is model.Loudness) project.BaseLines {
		return project.BaseLines{Levels: []model.PinLevel{{For: "all", Is: is, Reason: "r"}}}
	}
	change := func(value any) project.BaseLines {
		return project.BaseLines{Changes: []model.PinChange{{Rule: "go.a.1", Value: value, Reason: "r"}}}
	}
	allowed := func(b *model.Book) {
		b.Identity.Allow = []model.Allow{{Rule: "go.a.1", Project: "over-company", Reason: "r", Until: "9999-12-31"}}
	}
	below := func(b *model.Book) {
		b.Identity.Lock, b.Identity.Bases = nil, []model.Base{{Name: "group", Lock: []string{"go.a.1"}}}
	}
	unserved := func(b *model.Book) { b.Rules[0].Bindings[0].Tool = "lint-z" }
	for name, c := range map[string]struct {
		lines project.BaseLines
		edit  func(*model.Book)
		want  string
	}{
		"nothing":                 {},
		"a skip of the rule":      {lines: skip(model.Skip{Rule: "go.a.1"}), want: "rulebook.json:4: " + head + "the line of skip for go.a.1 leaves it out"},
		"a skip of its subject":   {lines: skip(model.Skip{Subject: "errors"}), want: head + "the line of skip for subject errors leaves it out"},
		"a skip of another":       {lines: skip(model.Skip{Rule: "go.b.1"})},
		"not taken":               {lines: project.BaseLines{Take: []model.Take{{Rule: "go.b.1"}}}, want: head + "this rulebook does not take it"},
		"report":                  {lines: level(model.LoudReport), want: head + "the line of level for all has it at report"},
		"warn":                    {lines: level(model.LoudWarn), want: head + "the line of level for all has it at warn"},
		"error":                   {lines: level(model.LoudError)},
		"a looser value":          {lines: change(int64(20)), want: head + "the line of change gives standin go.a.1 a looser value"},
		"a stricter value":        {lines: change(int64(5))},
		"a value nobody can rank": {lines: change(int64(5)), edit: unserved, want: "lint-z could not be asked"},
		"an allow":                {lines: skip(model.Skip{Rule: "go.a.1"}), edit: allowed, want: "a line of allow opens a locked rule for a project, not for a rulebook"},
		"a lock of a layer below": {lines: skip(model.Skip{Rule: "go.a.1"}), edit: below, want: "go.a.1 is locked by the rulebook group, and "},
		"the base's own warn":     {edit: func(b *model.Book) { b.Rules[0].Level = model.LoudWarn }},
		"its own report":          {edit: func(b *model.Book) { b.Rules[0].Level = model.LoudReport }},
		"a line below the base's error": {lines: level(model.LoudWarn), edit: func(b *model.Book) {
			b.Rules[0].Strength, b.Rules[0].Bindings[0].Severity, b.Rules[0].Level = model.Should, model.SeverityWarning, model.LoudError
		}, want: head + "the line of level for all has it at warn"},
	} {
		got := heldSays(t, c.lines, c.edit)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestARulebookIsHeldToItsBasesRequire: a line of the rulebook on a rule of the
// base holds each field the base, or a layer below it, asks for.
//
// Risk: the base asks who answers for a rule left out, and a rulebook on it
// leaves one out with nobody named.
func TestARulebookIsHeldToItsBasesRequire(t *testing.T) {
	t.Parallel()
	asks := func(b *model.Book) { b.Identity.Require = []string{project.FieldOwner} }
	below := func(b *model.Book) {
		b.Identity.Bases = []model.Base{{Name: "group", Require: []string{project.FieldOwner}, RequireRules: []string{"go.b.1"}}}
	}
	skip := project.BaseLines{Skips: []model.Skip{{Rule: "go.b.1", Reason: "r", Line: 4}}}
	owned := project.BaseLines{Skips: []model.Skip{{Rule: "go.b.1", Reason: "r", Owner: "o"}}}
	for name, c := range map[string]struct {
		lines project.BaseLines
		edit  func(*model.Book)
		want  string
	}{
		"a skip":          {skip, asks, "rulebook.json:4: skip of go.b.1 holds no owner, which the rulebook company asks for"},
		"a skip with one": {owned, asks, ""},
		"a change": {project.BaseLines{Changes: []model.PinChange{{Rule: "go.a.1", Value: int64(5), Reason: "r"}}}, asks,
			"change of go.a.1 holds no owner"},
		"a level": {project.BaseLines{Levels: []model.PinLevel{{For: "rule:go.b.1", Is: model.LoudError}}}, asks,
			"level of rule:go.b.1 holds no owner"},
		"a take":                   {project.BaseLines{Take: []model.Take{{Rule: "go.a.1"}, {Rule: "go.b.1"}}}, asks, ""},
		"a skip, a layer below":    {skip, below, "which the rulebook group asks for"},
		"a rule the layer has not": {project.BaseLines{Levels: []model.PinLevel{{For: "rule:go.a.1", Is: model.LoudError}}}, below, ""},
	} {
		got := heldSays(t, c.lines, c.edit)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
