package project_test

import (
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
	}
	for name, c := range map[string]struct {
		was, now, answered, tags []string
		rules                    []model.RuleID
	}{
		"nothing taken out":      {was: []string{"part:go", "kind:daemon"}, now: []string{"part:go", "kind:daemon"}},
		"a part":                 {[]string{"part:go", "part:ts", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil, []string{"part:ts"}, []model.RuleID{"ts.style.1"}},
		"a kind":                 {[]string{"part:go", "kind:cli", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil, []string{"kind:cli"}, []model.RuleID{"go.main.1"}},
		"a kind, one put in":     {[]string{"part:go", "kind:cli"}, []string{"part:go", "kind:library"}, nil, []string{"kind:cli"}, []model.RuleID{"go.main.1"}},
		"a kind put in":          {was: []string{"part:go", "kind:daemon"}, now: []string{"part:go", "kind:daemon", "kind:library"}},
		"a tag of no rule":       {was: []string{"part:go", "part:gone", "kind:daemon"}, now: []string{"part:go", "kind:daemon"}},
		"two, and one of a rule": {[]string{"part:go", "part:ts", "part:gone", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil, []string{"part:ts"}, []model.RuleID{"ts.style.1"}},
		"two a rule needs": {[]string{"part:go", "part:ts", "kind:cli", "kind:daemon"}, []string{"part:go", "kind:daemon"}, nil,
			[]string{"part:ts", "kind:cli"}, []model.RuleID{"ts.style.1", "go.main.1", "ts.main.1"}},
		"two, one answered": {[]string{"part:go", "part:ts", "kind:cli", "kind:daemon"}, []string{"part:go", "kind:daemon"}, []string{"part:ts"},
			[]string{"kind:cli"}, []model.RuleID{"go.main.1"}},
		"both answered": {was: []string{"part:go", "part:ts", "kind:cli", "kind:daemon"}, now: []string{"part:go", "kind:daemon"},
			answered: []string{"part:ts", "kind:cli"}},
	} {
		got := project.LostSince(project.ScopeFrom(c.was), project.ScopeFrom(c.now), "", c.answered, rules, project.Implications{})
		if !slices.Equal(got.Tags, c.tags) || !slices.Equal(got.Rules, c.rules) {
			t.Errorf("%s: lost %+v, want the tags %q and the rules %q", name, got, c.tags, c.rules)
		}
	}
}
