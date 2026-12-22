package root

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestARaisedExampleIsNotedOnThePlanAndAtTheEnd: the plan and the end of a run
// each note, once an example, its tool, its path and the sandboxed level, and
// a run that raised none notes nothing of the kind. Risk: a run that asks for
// a sandbox the person did not name, with no word on why.
func TestARaisedExampleIsNotedOnThePlanAndAtTheEnd(t *testing.T) {
	t.Parallel()
	raised := []coreapi.ProveCase{{Tool: "lint-a", Raised: "lint.config.go"}, {Tool: "lint-b", Raised: "sub/b.config.go"}}
	got := coreapi.Proved{Word: model.Done, Planned: append(slices.Clone(raised), raised[0], coreapi.ProveCase{Tool: "lint-a"})}
	noted := func(blocks []model.Block) (out []string) {
		for _, b := range blocks {
			if n, ok := b.(model.Note); ok && strings.Contains(n.Text, "at the sandboxed level") {
				out = append(out, n.Text)
			}
		}
		return out
	}
	s := &session{}
	for name, blocks := range map[string][]model.Block{"plan": s.provePlan(got), "end": s.proveLead(got)} {
		said := noted(blocks)
		if len(said) != len(raised) {
			t.Fatalf("%s: the notes are %q, want one an example", name, said)
		}
		for i, r := range raised {
			if !strings.HasPrefix(said[i], r.Tool+": ") || !strings.Contains(said[i], " "+r.Raised+" ") {
				t.Errorf("%s: note %d is %q, want the tool and the path of %+v", name, i, said[i], r)
			}
		}
	}
	if got := noted(s.provePlan(coreapi.Proved{})); len(got) != 0 {
		t.Errorf("a plan that raised none notes %q", got)
	}
}
