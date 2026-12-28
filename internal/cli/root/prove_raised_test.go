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
	for name, blocks := range map[string][]model.Block{"plan": s.provePlan(model.ProveRequest{}, got), "end": s.proveLead(model.ProveRequest{}, got)} {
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
	if got := noted(s.provePlan(model.ProveRequest{}, coreapi.Proved{})); len(got) != 0 {
		t.Errorf("a plan that raised none notes %q", got)
	}
}

// TestAToolNotRunForWantOfALevelSaysWhyAndBothWaysOn: the note of a tool whose
// plugin names no config files says why it was not run, names the sandbox
// setting's level and the isolated one, and says that an earlier result stands
// only where one does; a tool that also links a folder has a note for each.
// Risk: a run that leaves a tool out with no way on.
func TestAToolNotRunForWantOfALevelSaysWhyAndBothWaysOn(t *testing.T) {
	t.Parallel()
	const why, earlier = "does not name the config files", "from an earlier run"
	for name, c := range map[string]struct {
		link       model.ProveLink
		notes      int
		want, lack []string
	}{
		"not run":        {model.ProveLink{Tool: "lint-a", Unlisted: true, Unnamed: true}, 1, []string{"lint-a: not run: ", why, "--level sandboxed", "sandbox key", "--level isolated", "you trust"}, []string{earlier, "loads code from"}},
		"it stands":      {model.ProveLink{Tool: "lint-a", Unlisted: true, Unnamed: true, Stands: true}, 1, []string{why, earlier}, nil},
		"run":            {model.ProveLink{Tool: "lint-a", Unlisted: true}, 1, []string{why, "no example was weighed"}, []string{"not run"}},
		"linked as well": {model.ProveLink{Tool: "lint-a", Folder: "node_modules", Unlisted: true, Unnamed: true}, 2, []string{why, "loads code from the project's node_modules"}, nil},
	} {
		blocks := (&session{}).proveLead(model.ProveRequest{}, coreapi.Proved{Linked: []model.ProveLink{c.link}})
		var text strings.Builder
		for _, b := range blocks {
			text.WriteString(b.(model.Note).Text + "\n")
		}
		if len(blocks) != c.notes {
			t.Errorf("%s: %d notes, want %d: %q", name, len(blocks), c.notes, text.String())
		}
		for _, w := range c.want {
			if !strings.Contains(text.String(), w) {
				t.Errorf("%s: %q does not say %q", name, text.String(), w)
			}
		}
		for _, w := range c.lack {
			if strings.Contains(text.String(), w) {
				t.Errorf("%s: %q says %q", name, text.String(), w)
			}
		}
	}
}
