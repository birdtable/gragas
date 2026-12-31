package run_test

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// valuer is a change with two open values, which holds the answers.
type valuer struct {
	change
	got []string
}

func (v *valuer) OpenValues() []coreapi.OpenValue {
	return []coreapi.OpenValue{{Row: "one"}, {Row: "two"}}
}

func (v *valuer) AnswerValue(o coreapi.OpenValue, answer string) {
	v.got = append(v.got, o.Row+" "+answer)
}

// TestEachMovedValueIsAskedAboutOnce: keep or follow answers one value, any
// other answer and the end of the input leave it open, and nothing is asked
// where nobody can answer.
// Planted failure: enter is taken as keep.
func TestEachMovedValueIsAskedAboutOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answers, got []string
		ask          bool
	}{
		"keep and follow": {answers: []string{"keep", " Follow ", "y"}, got: []string{"one keep", "two follow"}, ask: true},
		"enter and other": {answers: []string{"", "yes", "y"}, ask: true},
		"the input ends":  {ask: true},
		"nobody to ask":   {answers: []string{"keep"}},
	} {
		h := &host{answers: c.answers}
		v := &valuer{}
		run.Run(context.Background(), h, plan(v, func(p *run.Plan) { p.Ask = c.ask }))
		if !slices.Equal(v.got, c.got) {
			t.Errorf("%s: answered %q, want %q", name, v.got, c.got)
		}
		if !c.ask && len(h.asked) != 0 {
			t.Errorf("%s: asked %q", name, h.asked)
		}
	}
}
