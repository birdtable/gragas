package project_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestLostSinceCountsTheMustRulesATagTookWithIt: a rule is lost where the tags
// of then put it in play, those of now do not, and those taken out and not
// answered for would again. Only the tags that a lost rule needs are named.
// Risk: a line for one tag hides the loss of another, or a tag that took
// nothing with it is a finding.
func TestLostSinceCountsTheMustRulesATagTookWithIt(t *testing.T) {
	t.Parallel()
	must := func(id string, edit ...func(*model.Rule)) model.Rule {
		r := model.Rule{ID: model.RuleID(id), Strength: model.Must, Status: model.Active}
		for _, e := range edit {
			e(&r)
		}
		return r
	}
	ofCLI := func(r *model.Rule) { r.Scope = &model.RuleScope{Kinds: []string{"cli"}} }
	rules := []model.Rule{
		must("go.errors.1"), must("ts.style.1"), must("go.main.1", ofCLI), must("ts.main.1", ofCLI),
		must("ts.style.2", func(r *model.Rule) { r.Strength = model.Should }),
		must("ts.style.3", func(r *model.Rule) { r.Status = model.Proposed }),
		must("go.main.2", func(r *model.Rule) {
			r.Exemptions = []model.Exemption{{Kinds: []string{"library"}, Reason: "It has no main."}}
		}),
		must("go.main.3", func(r *model.Rule) {
			r.Exemptions = []model.Exemption{{Kinds: []string{"web-app"}, Reason: "A page."}}
		}),
		must("go.main.4", func(r *model.Rule) {
			r.Exemptions = []model.Exemption{{Kinds: []string{"service"}, Reason: "It only answers."}}
		}),
	}
	implied := project.Implications{"kind:daemon": {"kind:service"}}
	for name, c := range map[string]struct {
		was, now, answered, tags []string
		rules                    []model.RuleID
	}{
		"nothing taken out":      {was: []string{"part:go", "kind:daemon"}, now: []string{"part:go", "kind:daemon"}},
		"a part":                 {[]string{"part:go", "part:ts", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil, []string{"part:ts"}, []model.RuleID{"ts.style.1"}},
		"a kind":                 {[]string{"part:go", "kind:cli", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil, []string{"kind:cli"}, []model.RuleID{"go.main.1"}},
		"a kind, one put in":     {[]string{"part:go", "kind:cli"}, []string{"part:go", "kind:library"}, nil, []string{"kind:cli"}, []model.RuleID{"go.main.1", "go.main.2"}},
		"a kind put in":          {was: []string{"part:go", "kind:daemon"}, now: []string{"part:go", "kind:daemon", "kind:library"}},
		"a tag of no rule":       {was: []string{"part:go", "part:gone", "kind:daemon"}, now: []string{"part:go", "kind:daemon"}},
		"two, and one of a rule": {[]string{"part:go", "part:ts", "part:gone", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil, []string{"part:ts"}, []model.RuleID{"ts.style.1"}},
		"two a rule needs": {[]string{"part:go", "part:ts", "kind:cli", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil,
			[]string{"part:ts", "kind:cli"}, []model.RuleID{"ts.style.1", "go.main.1", "ts.main.1"}},
		"two, one answered": {[]string{"part:go", "part:ts", "kind:cli", "kind:daemon"}, []string{"part:go", "kind:daemon"}, []string{"part:ts"},
			[]string{"kind:cli"}, []model.RuleID{"go.main.1"}},
		"both answered": {was: []string{"part:go", "part:ts", "kind:cli", "kind:daemon"}, now: []string{"part:go", "kind:daemon"},
			answered: []string{"part:ts", "kind:cli"}},
		"a kind taken out that leaves only exempt kinds": {[]string{"part:go", "kind:cli", "kind:web-app"}, []string{"part:go", "kind:web-app"}, nil,
			[]string{"kind:cli"}, []model.RuleID{"go.main.1", "go.main.3"}},
		"the same, answered": {was: []string{"part:go", "kind:cli", "kind:web-app"}, now: []string{"part:go", "kind:web-app"},
			answered: []string{"kind:cli"}},
	} {
		got := project.LostSince(project.ScopeFrom(c.was), project.ScopeFrom(c.now), "", c.answered, rules, project.Implications{})
		if !slices.Equal(got.Tags, c.tags) || !slices.Equal(got.Rules, c.rules) {
			t.Errorf("%s: lost %+v, want the tags %q and the rules %q", name, got, c.tags, c.rules)
		}
	}
	// the kind left is covered by the one it implies
	got := project.LostSince(project.ScopeFrom([]string{"part:go", "kind:cli", "kind:daemon"}), project.ScopeFrom([]string{"part:go", "kind:daemon"}).Implying(implied),
		"", nil, rules, implied)
	if want := []model.RuleID{"go.main.1", "go.main.4"}; !slices.Equal(got.Tags, []string{"kind:cli"}) || !slices.Equal(got.Rules, want) {
		t.Errorf("a kind that implies the exempt one is left: lost %+v, want kind:cli and the rules %q", got, want)
	}
}

// TestLiftedSinceNamesEachTagAddedThatTakesMustRulesOut: a tag that is new and
// whose exemption lifts must rules that were in play is named with their
// number, each such tag for itself, and one that lifts none is not named.
// Risk: a project adds a kind, 46 must rules go quiet and nobody is told.
func TestLiftedSinceNamesEachTagAddedThatTakesMustRulesOut(t *testing.T) {
	t.Parallel()
	must := func(id string, lifts ...model.Exemption) model.Rule {
		return model.Rule{ID: model.RuleID(id), Strength: model.Must, Status: model.Active, Exemptions: lifts}
	}
	by := func(kinds ...string) model.Exemption { return model.Exemption{Kinds: kinds} }
	// an exemption by kind holds only where it covers every declared kind, so a
	// tag added beside one it does not is shown by an exemption by tag
	tagged := func(tags ...string) model.Exemption { return model.Exemption{Tags: tags} }
	should, proposed := must("go.main.8", tagged("ships:binary")), must("go.main.9", tagged("ships:binary"))
	should.Strength, proposed.Status = model.Should, model.Proposed
	ofCLI := must("go.main.4", by("library"))
	ofCLI.Scope = &model.RuleScope{Kinds: []string{"cli"}}
	rules := []model.Rule{
		must("go.errors.1"), must("go.main.1", by("library")), must("go.main.2", by("library", "script")),
		must("go.main.3", model.Exemption{Tags: []string{"ships:binary"}, Paths: []string{"gen/**"}}), ofCLI,
		must("go.main.5", tagged("serves:browser", "runs:edge")),
		must("go.main.6", tagged("serves:browser", "runs:edge"), tagged("holds:data", "ships:image")),
		must("go.main.10", tagged("ships:binary")), must("go.main.11", tagged("ships:binary"), tagged("ships:module")),
		must("go.main.12", tagged("ships:binary")),
		must("ts.main.1", tagged("ships:binary")), should, proposed,
	}
	imp := project.Implications{"kind:sdk": {"kind:library"}}
	for name, c := range map[string]struct {
		was, now []string
		skip     []model.Skip
		want     []project.Lifted
	}{
		"nothing added":                         {was: []string{"part:go", "kind:library"}, now: []string{"part:go", "kind:library"}},
		"a kind beside one no exemption covers": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:cli", "kind:library"}},
		"a kind of no rule":                     {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:cli", "kind:daemon"}},
		"a part":                                {was: []string{"part:go", "kind:library"}, now: []string{"part:go", "part:ts", "kind:library"}},
		"a kind taken out":                      {was: []string{"part:go", "kind:cli", "kind:library"}, now: []string{"part:go", "kind:cli"}},
		"a kind in place of another, whose rule is lost with it": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:library"},
			want: []project.Lifted{{Tag: "kind:library", Rules: []model.RuleID{"go.main.1", "go.main.2"}}}},
		"two, each by itself": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:cli", "ships:binary", "ships:module"},
			want: []project.Lifted{{Tag: "ships:binary", Rules: []model.RuleID{"go.main.10", "go.main.11", "go.main.12"}}, {Tag: "ships:module", Rules: []model.RuleID{"go.main.11"}}}},
		"two, only together": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:cli", "serves:browser", "runs:edge"},
			want: []project.Lifted{{Tag: "serves:browser", Rules: []model.RuleID{"go.main.5", "go.main.6"}}, {Tag: "runs:edge", Rules: []model.RuleID{"go.main.5", "go.main.6"}}}},
		"two pairs, either enough": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:cli", "serves:browser", "holds:data", "runs:edge", "ships:image"},
			want: []project.Lifted{{Tag: "serves:browser", Rules: []model.RuleID{"go.main.5", "go.main.6"}}, {Tag: "holds:data", Rules: []model.RuleID{"go.main.6"}},
				{Tag: "runs:edge", Rules: []model.RuleID{"go.main.5", "go.main.6"}}, {Tag: "ships:image", Rules: []model.RuleID{"go.main.6"}}}},
		"one that implies it": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:sdk"},
			want: []project.Lifted{{Tag: "kind:sdk", Rules: []model.RuleID{"go.main.1", "go.main.2"}}}},
		"implied before": {was: []string{"part:go", "kind:sdk"}, now: []string{"part:go", "kind:sdk", "kind:library"}},
		"a rule left out by a line": {was: []string{"part:go", "kind:cli"}, now: []string{"part:go", "kind:cli", "ships:binary"},
			skip: []model.Skip{{Rule: "go.main.10", Reason: "Not here."}, {Rule: "go.main.11", In: []string{"."}, Reason: "Not here."}},
			want: []project.Lifted{{Tag: "ships:binary", Rules: []model.RuleID{"go.main.12"}}}},
	} {
		got := project.LiftedSince(project.ScopeFrom(c.was).Under("app", nil, c.skip, ""), project.ScopeFrom(c.now).Implying(imp), "app", rules, imp)
		if len(got)+len(c.want) > 0 && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: lifted %+v, want %+v", name, got, c.want)
		}
	}
}
