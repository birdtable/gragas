package root

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// notNamed is git's own not ready, as a rule word gets it.
type notNamed struct{ model.Refusal }

func (e notNamed) Error() string { return e.Observed() }

// noOne is a History whose git names no one.
type noOne struct {
	port.History
	err notNamed
}

func (h noOne) Who(context.Context, model.Root) (model.Identity, error) {
	return model.Identity{}, h.err
}

// TestARuleWordWithNoOneToNamePrintsEachLineThatSetsIt: where git names no one,
// a rule word ends not ready with what git lacks and each line that sets it, a
// line of its own; --json holds them in next and hint, joined by newlines.
// Nothing is written.
// Risk: a line that sets nothing, or one of the two, so the next run stops
// again. Planted: the refusal git gave passed over; one of its steps left out.
func TestARuleWordWithNoOneToNamePrintsEachLineThatSetsIt(t *testing.T) {
	t.Parallel()
	steps := []string{"git config --global user.name x", "git config --global user.email y"}
	r, err := model.NewRefusal(model.NotReady, "git config sets no user.name and user.email", nil, steps...)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	run := func(flags ...string) (*journalProcess, int) {
		j := ruleStoreRun(t, append([]string{"retire", "go.style.1", "--apply"}, flags...)...)
		j.p.History = func(string) (port.History, error) { return noOne{j.p.World.History, notNamed{r}}, nil }
		out.Reset()
		j.p.Stdout = &out
		return j, j.run()
	}
	j, code := run()
	if code != exit.NotReady || j.sc.closing() != model.NotReady || !strings.Contains(j.told(), r.Observed()) {
		t.Errorf("exit %d, want not ready and %q:\n%s", code, r.Observed(), j.told())
	}
	blocks := j.sc.out.Shown[len(j.sc.out.Shown)-1].Blocks()
	if c, ok := blocks[len(blocks)-1].(model.Closing); !ok || !slices.Equal(c.Next(), steps) {
		t.Errorf("the closing word gives the lines %q, want each of %q", c.Next(), steps)
	}
	if rules, _ := j.sc.out.File(j.root, "rules.jsonl"); rules != storedRule {
		t.Errorf("rules.jsonl changed:\n%s", rules)
	}
	_, code = run("--json")
	want := strings.Join(steps, "\n")
	if a := answered(t, out.String()); code != exit.NotReady || a.Next != want || a.Error == nil || a.Error.Hint != want {
		t.Errorf("exit %d, answer %+v, error %+v; want next and hint %q", code, a, a.Error, want)
	}
}
