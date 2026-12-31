package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheNarrowerLineSaysWhetherARuleApplies holds the order of the lines of
// take and skip, each case two lines that meet.
// Planted failures: a subject beats a rule, a folder loses to the whole
// project, a take beats a skip, or a rule no line takes still applies.
func TestTheNarrowerLineSaysWhetherARuleApplies(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.1", Aliases: []model.RuleID{"go.errors.9"}, Tags: []model.RuleTag{{Dimension: "subject", Tag: "subject.security"}}}
	security := model.Take{Subject: "security"}
	for name, c := range map[string]struct {
		take  []model.Take
		skips []model.Skip
		// whole is the verdict in the package, in and out those of a file under
		// old and of one beside it.
		whole, in, out project.Verdict
	}{
		"no take":                             {nil, nil, project.InScope, project.InScope, project.InScope},
		"its subject taken":                   {[]model.Take{security}, nil, project.InScope, project.InScope, project.InScope},
		"another subject alone":               {[]model.Take{{Subject: "testing"}}, nil, project.NotTaken, project.NotTaken, project.NotTaken},
		"taken by an alias":                   {[]model.Take{{Rule: "go.errors.9"}}, nil, project.InScope, project.InScope, project.InScope},
		"taken in a folder alone":             {[]model.Take{{Subject: "security", In: []string{"old"}}}, nil, project.InScope, project.InScope, project.NotTaken},
		"a skip of its subject":               {nil, []model.Skip{{Subject: "security"}}, project.LeftOut, project.LeftOut, project.LeftOut},
		"skip beats take":                     {[]model.Take{security}, []model.Skip{{Subject: "security"}}, project.LeftOut, project.LeftOut, project.LeftOut},
		"a rule taken beats a subject skip":   {[]model.Take{{Rule: "go.errors.1"}}, []model.Skip{{Subject: "security"}}, project.InScope, project.InScope, project.InScope},
		"a rule skipped beats a subject take": {[]model.Take{security}, []model.Skip{{Rule: "go.errors.1"}}, project.LeftOut, project.LeftOut, project.LeftOut},
		"the narrower folder takes":           {[]model.Take{{Subject: "security", In: []string{"old"}}}, []model.Skip{{Subject: "security"}}, project.InScope, project.InScope, project.LeftOut},
		"the narrower folder skips":           {[]model.Take{security}, []model.Skip{{Subject: "security", In: []string{"old"}}}, project.InScope, project.LeftOut, project.InScope},
		"a rule beats a narrower subject":     {[]model.Take{{Subject: "security", In: []string{"old"}}}, []model.Skip{{Rule: "go.errors.1"}}, project.LeftOut, project.LeftOut, project.LeftOut},
		"a skip that has ended":               {[]model.Take{security}, []model.Skip{{Subject: "security", Until: "2026-01-01"}}, project.InScope, project.InScope, project.InScope},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := project.ScopeFrom([]string{"part:go"}).Under("svc", c.take, c.skips, "2026-06-01").Applies(rule)
			if a.Verdict != c.whole {
				t.Errorf("verdict %v, want %v", a.Verdict, c.whole)
			}
			for file, want := range map[string]project.Verdict{"svc/old/a.go": c.in, "svc/new/a.go": c.out} {
				if got := a.File(file, nil); got != want {
					t.Errorf("%s: verdict %v, want %v", file, got, want)
				}
			}
		})
	}
}

// TestThePinSaysWhatItTakes reads and writes back the take member, and a skip
// of a subject.
// Planted failures: two lines that tie are read and one wins unsaid, or a line
// that names both or neither is read.
func TestThePinSaysWhatItTakes(t *testing.T) {
	t.Parallel()
	pin := func(take, skip string) string {
		return `{"format":1,"rulebooks":[{"name":"acme","source":"rulebook","take":` + take + `}],"tags":["part:go"],"skip":` + skip + `}`
	}
	p, err := project.ParsePin(pinNames(t), "pin.json", []byte(pin(`[{"subject":"security"},{"rule":"go.errors.1","in":["cmd"]}]`, `[{"subject":"style","reason":"Why."}]`)))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Take) != 2 || p.Take[0].Subject != "security" || p.Take[1].Rule != "go.errors.1" || p.Skips[0].Subject != "style" {
		t.Errorf("read %+v and %+v", p.Take, p.Skips)
	}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Take) != 2 || again.Take[1].In[0] != "cmd" {
		t.Errorf("written and read again: %+v", again.Take)
	}
	for name, c := range map[string]struct{ take, skip, says string }{
		"an empty take":       {`[]`, `[]`, "at least one object"},
		"rule and subject":    {`[{"rule":"go.errors.1","subject":"security"}]`, `[]`, "one of the two"},
		"neither":             {`[{"in":["cmd"]}]`, `[]`, "one of the two"},
		"an unknown member":   {`[{"subject":"security","until":"2027-01-01"}]`, `[]`, "until"},
		"a tie":               {`[{"subject":"security"},{"subject":"security"}]`, `[]`, "which of two lines of take holds"},
		"a tie in one folder": {`[{"rule":"go.errors.1","in":["a","b"]},{"rule":"go.errors.1","in":["b"]}]`, `[]`, "which of two lines of take holds"},
		"a rulebook named":    {`[{"rule":"acme:go.errors.1"}]`, `[]`, "of its own rulebook"},
		"a skip of two":       {`[{"subject":"security"}]`, `[{"subject":"style","rule":"go.errors.1"}]`, "one of rule, subject and tag"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", []byte(pin(c.take, c.skip)))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
}

// TestALineOfASubjectStandsForItsRules holds the lines that what asks by a
// rule's id reads.
// Risk: a rule that a line of take keeps is listed as left out, or a rule that
// a subject leaves out is counted as held.
func TestALineOfASubjectStandsForItsRules(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.errors.1", Tags: []model.RuleTag{{Dimension: "subject", Tag: "subject.security"}}}}
	skip := []model.Skip{{Subject: "security", In: []string{"a", "b"}}}
	for name, c := range map[string]struct {
		take []model.Take
		in   []string
	}{
		"no take":                 {nil, []string{"a", "b"}},
		"the subject taken":       {[]model.Take{{Subject: "security"}}, []string{"a", "b"}},
		"the rule taken":          {[]model.Take{{Rule: "go.errors.1"}}, nil},
		"the rule taken in one":   {[]model.Take{{Rule: "go.errors.1", In: []string{"a"}}}, []string{"b"}},
		"the rule taken below it": {[]model.Take{{Rule: "go.errors.1", In: []string{"a/x"}}}, []string{"b"}},
	} {
		got := project.LineSkips(c.take, project.LineSkips(c.take, skip, rules), rules)
		var in []string
		for _, k := range got {
			if project.BySubject(k) {
				in = append(in, k.In...)
			}
		}
		if !slices.Equal(in, c.in) || !project.OfSubject(got[0]) {
			t.Errorf("%s: the rule's lines are in %v of %+v, want %v", name, in, got, c.in)
		}
	}
}

// TestStatusCountsTheRulesNotTaken: an active rule that fits and no line of
// take names is counted; one taken in a folder, or left out by a line of skip,
// is not.
func TestStatusCountsTheRulesNotTaken(t *testing.T) {
	t.Parallel()
	rule := func(id string) model.Rule { return model.Rule{ID: model.RuleID(id), Status: model.Active} }
	retired := rule("go.a.5")
	retired.Status = model.Retired
	book := model.Book{Rules: []model.Rule{rule("go.a.1"), rule("go.a.2"), rule("go.a.3"), rule("go.a.4"), retired}}
	pin := model.Pin{
		Tags:  []string{"part:go"},
		Take:  []model.Take{{Rule: "go.a.1"}, {Rule: "go.a.2", In: []string{"cmd"}}},
		Skips: []model.Skip{{Rule: "go.a.3", Reason: "r"}},
	}
	for name, c := range map[string]struct {
		pin  model.Pin
		want int
	}{"with a take": {pin, 1}, "with none": {model.Pin{Tags: []string{"part:go"}}, 0}} {
		got := project.Status(project.StatusInput{Book: book, Loaded: project.Loaded{Pin: c.pin}})
		if got.RulesNotTaken != c.want {
			t.Errorf("%s: %d rules not taken, want %d", name, got.RulesNotTaken, c.want)
		}
	}
}
