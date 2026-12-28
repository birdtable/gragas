package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleAnotherBindingJudgedIsNotUnjudged checks what counts as judged beside a recorded binding. Risk: a rule a key
// of gragas's own or the tier contract judged is red, or one whose config was left out is missing from the finding.
func TestARuleAnotherBindingJudgedIsNotUnjudged(t *testing.T) {
	t.Parallel()
	tiers := model.Binding{Tool: audit.Program, Key: audit.KeyTiers}
	other := model.Binding{Tool: "golangci-lint", Key: "linters.errcheck"}
	for name, c := range map[string]struct {
		bind   model.Binding
		judged []audit.Judged
		held   bool
		want   bool
	}{
		"the tier contract judged":   {bind: tiers, held: true, want: true},
		"the tier contract did not":  {bind: tiers},
		"a config compared":          {bind: other, judged: []audit.Judged{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key}}, want: true},
		"compared and not held":      {bind: other, judged: []audit.Judged{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key, Why: whyWeaker}}, want: true},
		"a config left out":          {bind: other, judged: leftOut(other.Tool, []audit.Binding{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key}})},
		"a binding no read spoke of": {bind: other, judged: unspoken([]audit.Binding{{Rule: "a.b.1", Tool: other.Tool, Key: other.Key}}, nil)},
		"no read at all":             {bind: other},
	} {
		book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{c.bind}}}}
		from := holdsFrom{book: book, judged: c.judged, contract: func(string) bool { return c.held }}
		if got := judgedElsewhere(from)("a.b.1"); got != c.want {
			t.Errorf("%s: judged %v, want %v", name, got, c.want)
		}
	}
}

// TestAMustRuleThatWaitsForAPlaceIsNotJudged checks a rule whose binding waits for a place the pin does not name.
// Risk: the rule is checked nowhere and the check ends done.
func TestAMustRuleThatWaitsForAPlaceIsNotJudged(t *testing.T) {
	t.Parallel()
	bd := model.Binding{Tool: "standin", Key: "k", Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths", Example: `["a"]`}}},
		Rules:      []model.Rule{{ID: "a.b.1", Status: model.Active, Strength: model.Must, Bindings: []model.Binding{bd}}},
	}
	inPlay := []audit.Binding{{Rule: "a.b.1", Tool: "standin", Key: "k"}}
	waits := map[waitingBinding]bool{{"a.b.1", "standin", "k"}: true}
	for name, c := range map[string]struct {
		waits     map[waitingBinding]bool
		elsewhere bool
		held      []model.HeldRow
		waived    bool
		want      int
	}{
		"it waits":               {waits: waits, want: 1},
		"nothing waits":          {},
		"another binding judged": {waits: waits, elsewhere: true},
		"a check of the project": {waits: waits, held: []model.HeldRow{{Rule: "a.b.1"}}},
		"a waiver stands for it": {waits: waits, waived: true},
	} {
		got := unplacedRules(book, inPlay, pluginTools{waits: c.waits}, model.ProjectCheck{ProjectChecks: c.held},
			func(model.RuleID) bool { return c.elsewhere }, func(string) (string, bool) { return "", c.waived })
		if len(got) != c.want || c.want == 1 && (got[0].missing != "waits for views" || got[0].add != "name views in the pin's places") {
			t.Errorf("%s: %+v, want %d", name, got, c.want)
		}
	}
}
