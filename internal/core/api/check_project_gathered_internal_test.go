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
