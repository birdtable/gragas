package coreapi

import (
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

func members(names ...string) map[string]any {
	of := map[string]any{}
	for _, n := range names {
		of[n] = "on"
	}
	return map[string]any{"rules": of}
}

// sharedEntry is the entry of one key at target that each rule of bound states with
// its options, joined as a release ships it.
func sharedEntry(t *testing.T, target model.TargetType, joined map[string]any, bound map[model.RuleID]map[string]any) link.Entry {
	t.Helper()
	e := link.Entry{Binding: model.Binding{Tool: "golangci-lint", Target: target, Key: "depguard", Severity: model.SeverityError, Options: joined, MembersAdd: []string{"rules"}}}
	for _, id := range []model.RuleID{"go.a.1", "web.b.1"} {
		options, ok := bound[id]
		if !ok {
			continue
		}
		b := e.Binding
		b.Options = options
		e.Rules = append(e.Rules, id)
		e.Bound = append(e.Bound, link.Bound{Rule: id, Binding: b})
	}
	return e
}

func optionsOf(t *testing.T, entries []plugin.BuildEntry) []string {
	t.Helper()
	out := []string{}
	for _, e := range entries {
		text := "none"
		if e.Options != nil {
			b, err := canon.Encode(e.Options, canon.Canonical)
			if err != nil {
				t.Fatal(err)
			}
			text = string(b)
		}
		out = append(out, text)
	}
	return out
}

// TestAPackageIsAskedForTheOptionsOfTheRulesTheProjectFollows. Risk: a rule no
// package follows leaves its options in every package's entry.
func TestAPackageIsAskedForTheOptionsOfTheRulesTheProjectFollows(t *testing.T) {
	t.Parallel()
	const (
		a    = `{"rules":{"a":"on"}}`
		b    = `{"rules":{"b":"on"}}`
		both = `{"rules":{"a":"on","b":"on"}}`
	)
	rules := []model.Rule{{ID: "go.a.1"}, {ID: "web.b.1"}}
	apart := []model.Rule{{ID: "go.a.1", Scope: &model.RuleScope{Paths: []string{"x/**"}}}, {ID: "web.b.1"}}
	two := func(o map[model.RuleID]map[string]any) []link.Entry {
		return []link.Entry{sharedEntry(t, "s", members("a", "b"), o)}
	}
	plain := two(map[model.RuleID]map[string]any{"go.a.1": members("a"), "web.b.1": members("b")})
	emptied := []link.Entry{sharedEntry(t, "s", members("b"), map[model.RuleID]map[string]any{"go.a.1": nil, "web.b.1": members("b")})}
	atTwo := []link.Entry{
		sharedEntry(t, "s", members("a", "b"), map[model.RuleID]map[string]any{"go.a.1": members("a")}),
		sharedEntry(t, "u", members("a", "b"), map[model.RuleID]map[string]any{"web.b.1": members("b")}),
	}
	perTarget := []link.Entry{
		sharedEntry(t, "s", members("a"), map[model.RuleID]map[string]any{"go.a.1": members("a")}),
		sharedEntry(t, "u", members("b"), map[model.RuleID]map[string]any{"web.b.1": members("b")}),
	}
	for _, c := range []struct {
		name     string
		rules    []model.Rule
		byHand   []string
		entries  []link.Entry
		packages [][]string // the parts of each
		want     [][]string // the options of each package's entries
	}{
		{"one of two followed", rules, nil, plain, [][]string{{"go"}}, [][]string{{a}}},
		{"a place emptied the one followed", rules, nil, emptied, [][]string{{"go"}}, [][]string{{"none"}}},
		{"a place emptied one of two followed", rules, nil, emptied, [][]string{{"go", "web"}}, [][]string{{b}}},
		{"both followed", rules, nil, plain, [][]string{{"go", "web"}}, [][]string{{both}}},
		{"each in a package", rules, nil, plain, [][]string{{"go"}, {"go", "web"}}, [][]string{{both}, {both}}},
		{"two sets of files", apart, nil, plain, [][]string{{"go", "web"}}, [][]string{{both, both}}},
		{"two targets", rules, nil, atTwo, [][]string{{"go", "web"}}, [][]string{{both, both}}},
		{"two targets by hand", rules, []string{"golangci-lint"}, perTarget, [][]string{{"go", "web"}}, [][]string{{a, b}}},
	} {
		book := model.Book{Rules: c.rules, Identity: model.RulebookIdentity{HandWrittenPresets: c.byHand}}
		var units []unit
		for i, parts := range c.packages {
			units = append(units, unit{dir: []string{"one", "two"}[i], scope: project.ScopeFrom(model.DeclaredTags(parts, nil))})
		}
		got, err := buildPackages(book, "golangci-lint", units, c.entries)
		if err != nil {
			t.Fatal(err)
		}
		var said [][]string
		for _, p := range got {
			said = append(said, optionsOf(t, p.Entries))
		}
		if !slices.EqualFunc(said, c.want, slices.Equal[[]string]) {
			t.Errorf("%s: the options are %q, want %q", c.name, said, c.want)
		}
	}

	release, _, err := releaseBuild(model.Book{Rules: rules}, "golangci-lint", plugin.Tool{ToolVersions: ">=1.0.0", Build: &plugin.ManifestBuild{}}, nil, plain)
	if err != nil {
		t.Fatal(err)
	}
	if said := optionsOf(t, release.Packages[0].Entries); !slices.Equal(said, []string{both}) {
		t.Errorf("the release asks for %q, want both", said)
	}
	whole, err := link.Narrowed(everyRule, plain, false)
	if err != nil || !reflect.DeepEqual(whole, plain) {
		t.Errorf("with every rule judged: %+v, %v, want the entries as they are", whole, err)
	}
}

// TestCheckAsksTheOptionsOfTheRulesTheProjectFollows. Risk: check holds a
// project to the options of a rule no package follows, which the build leaves
// out of its files.
func TestCheckAsksTheOptionsOfTheRulesTheProjectFollows(t *testing.T) {
	t.Parallel()
	bound := func(name string) []model.Binding {
		return []model.Binding{{Tool: "golangci-lint", Target: "s", Key: "depguard", Severity: model.SeverityError, Options: members(name), MembersAdd: []string{"rules"}}}
	}
	book := model.Book{Rules: []model.Rule{
		{ID: "go.a.1", Status: model.Active, Bindings: bound("a")},
		{ID: "web.b.1", Status: model.Active, Bindings: bound("b")},
	}}
	followed := func(id model.RuleID) bool { return id == "go.a.1" }
	entry := func(names ...string) plugin.Entry {
		set := canon.Object{}
		for _, n := range names {
			set[n] = canon.String("on")
		}
		severity := plugin.Severity("error")
		return plugin.Entry{Key: "depguard", On: true, Severity: &severity, Options: canon.Object{"rules": set}}
	}

	// a tool read by its rows
	weighed := weigh(book, func(s string) string { return s }, followed)
	row := audit.Binding{Rule: "go.a.1", Tool: "golangci-lint", Key: "depguard"}
	if said, _ := weighed(row, entry("a")); said != "" {
		t.Errorf("the config that holds the followed rule's options: %q", said)
	}

	// a tool read by its plugin, whose release preset holds every option
	p := pluginTools{book: book, judged: followed}
	at := boundIn(book, func(r model.Rule, _ model.Binding) bool { return followed(r.ID) })
	for name, c := range map[string]struct {
		runs     []string
		findings int
	}{
		"the followed rule's option":      {runs: []string{"a"}},
		"the followed rule's option gone": {findings: 1},
	} {
		want := toolConfig{Entries: []plugin.Entry{entry("a", "b")}}
		got := toolConfig{Entries: []plugin.Entry{entry(c.runs...)}}
		p.dropUnjudged("golangci-lint", at, &want, &got)
		findings, unchecked, _ := heldFindings("golangci-lint", "golangci.yml", at, want, got, noWaiver)
		if len(findings) != c.findings || len(unchecked) > 0 {
			t.Errorf("%s: got %+v, %q", name, findings, unchecked)
		}
	}
}
