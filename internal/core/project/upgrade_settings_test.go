package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// linter is the entry key of the tool lint, an error, with value.
func linter(key string, value any) model.Binding {
	return model.Binding{Tool: "lint", Target: "source", Key: key, Value: value, Severity: model.SeverityError, Rung: 1}
}

// settingsMove is an upgrade in which the one rule go.size.5 goes from the
// entries was to the entries now and nothing else moves.
func settingsMove(status model.Status, was, now []model.Binding) project.UpgradeInput {
	rule := func(bs []model.Binding) []model.Rule {
		return []model.Rule{{ID: "go.size.5", Status: status, Strength: model.Must, Bindings: bs}}
	}
	return project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.3.0", Old: rule(was), New: rule(now)}
}

// TestThePlanSaysEachSettingOfARuleThatChanges: a rule whose status and strength
// stay as they were has a line for each entry of a tool that is new, gone or set
// otherwise. A value reads alike however its file wrote it, a long one or a list
// is named and not said, and a review question is no entry.
// Risk: a release tightens a limit, the plan says nothing of it, and the check is
// red after the yes. Planted: each comparison left out, and the numbers compared
// by their Go type.
func TestThePlanSaysEachSettingOfARuleThatChanges(t *testing.T) {
	t.Parallel()
	with := func(b model.Binding, change func(*model.Binding)) []model.Binding {
		change(&b)
		return []model.Binding{b}
	}
	size := linter("max-lines", 300)
	inOrder := ordered.NewMap(1)
	inOrder.Set("max", int64(3), 1)
	question := model.Binding{Tool: "review", Key: "Is it small?", Rung: model.MaxRung}
	for name, c := range map[string]struct {
		was, now []model.Binding
		want     []string
	}{
		"nothing":             {was: []model.Binding{size}, now: []model.Binding{size}},
		"a value":             {was: []model.Binding{size}, now: []model.Binding{linter("max-lines", 400)}, want: []string{"max-lines of lint: value 300 to 400"}},
		"a value comes":       {was: []model.Binding{linter("max-lines", nil)}, now: []model.Binding{size}, want: []string{"max-lines of lint: value none to 300"}},
		"a word":              {was: []model.Binding{linter("style", "tab")}, now: []model.Binding{linter("style", "a\nb")}, want: []string{`style of lint: value "tab" to "a\\nb"`}},
		"a long word":         {was: []model.Binding{linter("style", "tab")}, now: []model.Binding{linter("style", strings.Repeat("a", 61))}, want: []string{"style of lint: value is another"}},
		"a list":              {was: []model.Binding{linter("deny", []any{"a"})}, now: []model.Binding{linter("deny", []any{"a", "b"})}, want: []string{"deny of lint: value is another"}},
		"another type alone":  {was: []model.Binding{size}, now: []model.Binding{linter("max-lines", int64(300))}},
		"another map alone":   {was: []model.Binding{linter("size", inOrder)}, now: []model.Binding{linter("size", map[string]any{"max": 3})}},
		"the severity":        {was: []model.Binding{size}, now: with(size, func(b *model.Binding) { b.Severity = model.SeverityWarning }), want: []string{"max-lines of lint: severity error to warning"}},
		"an option, by name":  {was: with(size, func(b *model.Binding) { b.Options = map[string]any{"z": true, "a": 1} }), now: with(size, func(b *model.Binding) { b.Options = map[string]any{"a": 2} }), want: []string{"max-lines of lint: option a 1 to 2", "max-lines of lint: option z true to none"}},
		"what fills it":       {was: []model.Binding{size}, now: with(size, func(b *model.Binding) { b.Fills = map[string]any{"/a": "views"} }), want: []string{"max-lines of lint: what fills it from the project's places is another"}},
		"an entry comes":      {was: nil, now: []model.Binding{size}, want: []string{"max-lines of lint holds it now"}},
		"an entry goes":       {was: []model.Binding{size}, now: nil, want: []string{"max-lines of lint holds it no more"}},
		"another target":      {was: []model.Binding{size}, now: with(size, func(b *model.Binding) { b.Target = "file" }), want: []string{"max-lines of lint holds it now", "max-lines of lint holds it no more"}},
		"two of one key":      {was: []model.Binding{size, linter("max-lines", 500)}, now: []model.Binding{size, linter("max-lines", 600)}, want: []string{"max-lines of lint: value 500 to 600"}},
		"a review question":   {was: []model.Binding{size}, now: []model.Binding{size, question}},
		"what a person reads": {was: []model.Binding{size}, now: with(size, func(b *model.Binding) { b.Remedy, b.Misses, b.Pair = "fix", "half", 2 })},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var want []string
			for _, l := range c.want {
				want = append(want, "rule go.size.5: "+l)
			}
			if got := ruleLines(t, settingsMove(model.Active, c.was, c.now)); !slices.Equal(got, want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// TestASettingIsSaidForTheProjectAlone: the settings of a rule that holds nothing
// have no line, those of a rule of other parts are in its number, and those of a
// tool of other parts are counted beside it.
// Risk: a plan fills with the settings of tools the project never runs, or leaves
// them out without a word.
func TestASettingIsSaidForTheProjectAlone(t *testing.T) {
	t.Parallel()
	was, now := []model.Binding{linter("max-lines", 300)}, []model.Binding{linter("max-lines", 400)}
	for status, lines := range map[model.Status]int{model.Active: 1, model.Trial: 1, model.Proposed: 0, model.Retired: 0} {
		if got := ruleLines(t, settingsMove(status, was, now)); len(got) != lines {
			t.Errorf("%s: %q, want %d lines", status, got, lines)
		}
	}
	last := func(in project.UpgradeInput) string {
		_, secs := project.PlanUpgrade(in)
		lines := sectionOf(t, secs, project.UpgradeChanges)
		if len(lines) != 2 {
			t.Errorf("%q, want the step and one line", lines)
		}
		return lines[len(lines)-1]
	}
	in := settingsMove(model.Active, was, now)
	in.OtherTools = []string{"lint"}
	if got := last(in); got != "1 setting changes of a tool that is for other parts than this project's, and is not listed" {
		t.Errorf("one: %q", got)
	}
	in = settingsMove(model.Active, append(was, linter("a", 1)), append(now, linter("a", 2)))
	in.OtherTools = []string{"lint"}
	if got := last(in); got != "2 settings change of tools that are for other parts than this project's, and are not listed" {
		t.Errorf("two: %q", got)
	}
	in.OldScopes, in.NewScopes = []project.Scope{{Parts: []string{"web"}}}, []project.Scope{{Parts: []string{"web"}}}
	if got := last(in); !strings.HasPrefix(got, "1 rule ") {
		t.Errorf("a rule of another part: %q", got)
	}
}

// TestASettingsWordsAreHidden: the key, the tool, the value and an option of an
// entry are masked where they stand, before they are escaped, and the plan itself
// is what it is without a mask.
// Risk: a release's setting says a listed name on a screen. Planted: each word in
// turn said as it is.
func TestASettingsWordsAreHidden(t *testing.T) {
	t.Parallel()
	const word = "zorbquux"
	entry := func(tool, key, value, option string) []model.Binding {
		b := linter(key, value)
		b.Tool, b.Options = tool, map[string]any{option: value}
		return []model.Binding{b}
	}
	for name, c := range map[string]struct {
		was, now []model.Binding
		lines    int
	}{
		"the tool":  {entry(word, "k", "a", "o"), entry(word, "k", "b", "o"), 2},
		"the key":   {entry("lint", "\n"+word, "a", "o"), entry("lint", "\n"+word, "b", "o"), 2},
		"the value": {entry("lint", "k", "\n"+word, "o"), entry("lint", "k", "b", "o"), 2},
		"an option": {entry("lint", "k", "a", "\n"+word), entry("lint", "k", "b", "\n"+word), 2},
		"it comes":  {nil, entry("lint", "\n"+word, "a", "o"), 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := settingsMove(model.Active, c.was, c.now)
			in.Say = hides(word)
			_, secs := project.PlanUpgrade(in)
			held := strings.Join(secs[0].Lines, "\n")
			if len(secs[0].Lines) != c.lines+1 || !strings.Contains(held, word) {
				t.Errorf("the plan holds\n%s", held)
			}
			if secs[0].Shown == nil {
				t.Fatal("the plan has no shown form")
			}
			if shown := strings.Join(secs[0].Shown.Lines, "\n"); len(secs[0].Shown.Lines) != c.lines+1 || strings.Contains(shown, word) || !strings.Contains(shown, "<name>") {
				t.Errorf("the plan shows\n%s", shown)
			}
		})
	}
}

// TestALoginIsInNoLineOfThePlan: each word of an entry, and of a changelog's entry,
// goes through NoLogin before it is escaped, in the lines the plan holds and in those
// it shows, and a value it changes is said as another one.
// Risk: a password a release wrote in a setting is kept in the plan's file, or is
// found no more behind an escape. Planted: each word in turn said as it is, the
// escape before the hiding, and the held lines without it.
func TestALoginIsInNoLineOfThePlan(t *testing.T) {
	t.Parallel()
	const word = "zorbquux"
	entry := func(tool, key string, value any, options map[string]any) []model.Binding {
		b := linter(key, value)
		b.Tool, b.Options = tool, options
		return []model.Binding{b}
	}
	asked := func(e model.ChangelogEntry) *model.Changelog {
		e.Entity, e.Change = "rule:go.size.5", "tightened"
		return &model.Changelog{Releases: []model.ChangelogRelease{{Version: "1.3.0", Entries: []model.ChangelogEntry{e}}, {Version: "1.2.0"}}}
	}
	same := entry("lint", "k", 1, nil)
	for name, c := range map[string]struct {
		was, now []model.Binding
		log      *model.Changelog
		want     string
	}{
		"the tool":             {was: entry(word, "k", 1, nil), now: entry(word, "k", 2, nil), want: "k of <name>: value 1 to 2"},
		"the key":              {was: entry("lint", "\n"+word, 1, nil), now: entry("lint", "\n"+word, 2, nil), want: "<name> of lint: value 1 to 2"},
		"the value":            {was: entry("lint", "k", "a", nil), now: entry("lint", "k", "\n"+word, nil), want: "k of lint: value is another"},
		"an option's name":     {was: same, now: entry("lint", "k", 1, map[string]any{"\n" + word: 1}), want: "k of lint: option <name> none to 1"},
		"an option's value":    {was: same, now: entry("lint", "k", 1, map[string]any{"o": "\n" + word}), want: "k of lint: option o is another"},
		"a changelog's to do":  {was: same, now: same, log: asked(model.ChangelogEntry{ConsumerAction: "\n" + word}), want: "to do: <name>"},
		"a changelog's words":  {was: same, now: same, log: asked(model.ChangelogEntry{Sentence: "\n" + word}), want: "in 1.3.0; <name>"},
		"a changelog's remedy": {was: same, now: same, log: asked(model.ChangelogEntry{Remedy: "\n" + word}), want: "remedy: <name>"},
		"a changelog's link":   {was: same, now: same, log: asked(model.ChangelogEntry{Diff: "\n" + word}), want: "diff: <name>"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := settingsMove(model.Active, c.was, c.now)
			in.Changelog, in.Say, in.NoLogin = c.log, asItIs, hides(word)
			_, secs := project.PlanUpgrade(in)
			var held, shown []string
			for _, s := range secs {
				held, shown = append(held, s.Lines...), append(shown, s.Shown.Lines...)
			}
			if all := strings.Join(held, "\n"); strings.Contains(all, word) || !strings.Contains(all, c.want) || !slices.Equal(held, shown) {
				t.Errorf("the plan holds\n%s\nand shows\n%s\nwant %q in both", all, strings.Join(shown, "\n"), c.want)
			}
		})
	}
}

// TestALoginIsHiddenBeforeAName: a word loses its login before the names list has it.
// Risk: a listed name inside a login is hidden, what is left is a login no more, and
// its password is shown. Planted: the names first.
func TestALoginIsHiddenBeforeAName(t *testing.T) {
	t.Parallel()
	in := settingsMove(model.Active, nil, []model.Binding{linter("someone:zq12pw", 1)})
	in.Say = func(text string) string { return strings.ReplaceAll(text, "someone", "<name>") }
	in.NoLogin = func(text string) string { return strings.ReplaceAll(text, "someone:zq12pw", "<login>") }
	_, secs := project.PlanUpgrade(in)
	if got, want := secs[0].Shown.Lines[1], "rule go.size.5: <login> of lint holds it now"; got != want {
		t.Errorf("the plan shows %q, want %q", got, want)
	}
}
