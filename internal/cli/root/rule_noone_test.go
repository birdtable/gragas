package root

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// notNamed is git's own refusal, not ready or refused, as a rule word gets it.
type notNamed struct{ model.Refusal }

func (e notNamed) Error() string { return e.Observed() }

// noOne is a History whose git names no one.
type noOne struct {
	port.History
	err error
}

func (h noOne) Who(context.Context, model.Root) (model.Identity, error) {
	return model.Identity{}, h.err
}

// TestARuleWordWithNoOneToNamePrintsEachLineThatSetsIt: where git names no one,
// a rule word ends not ready with what git lacks and each line that sets it, a
// line of its own; --json holds them in next and hint, joined by newlines. A git
// that is refused ends the word refused, with git's own line. Nothing is written.
// Risk: a line that sets nothing, or one of the two, so the next run stops
// again; a git unsafe to run told as a name to set. Planted: the refusal git
// gave passed over; one of its steps left out; each refusal ended not ready.
func TestARuleWordWithNoOneToNamePrintsEachLineThatSetsIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		word     model.Word
		code     int
		observed string
		steps    []string
	}{
		"no one named": {model.NotReady, exit.NotReady, "git config sets no user.name and user.email", []string{"git config --global user.name x", "git config --global user.email y"}},
		"git refused":  {model.Refused, exit.Refused, "the git the settings name is not one to run", []string{"set programs.git to a git only you can change"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, err := model.NewRefusal(c.word, c.observed, nil, c.steps...)
			if err != nil {
				t.Fatal(err)
			}
			j, code := noOneRun(t, notNamed{r}, nil)
			if code != c.code || j.sc.closing() != c.word || !strings.Contains(j.told(), c.observed) {
				t.Errorf("exit %d, want %q and %q:\n%s", code, c.word, c.observed, j.told())
			}
			if next := lastNext(t, j); !slices.Equal(next, c.steps) {
				t.Errorf("the closing word gives the lines %q, want each of %q", next, c.steps)
			}
			var out strings.Builder
			_, code = noOneRun(t, notNamed{r}, &out)
			want := strings.Join(c.steps, "\n")
			if a := answered(t, out.String()); code != c.code || a.Next != want || a.Error == nil || a.Error.Hint != want {
				t.Errorf("exit %d, answer %+v, error %+v; want next and hint %q", code, a, a.Error, want)
			}
		})
	}
}

// TestARuleWordWhoseGitFailsSaysTheFailureAndNoNameToSet: where git itself
// fails when it is asked who makes the change, a rule word ends failed with
// git's words and no git config line, on the screen and in --json. Nothing is
// written.
// Risk: a person sets a name that was set all along and the run stops again.
// Planted: the ending not ready with git config user.name.
func TestARuleWordWhoseGitFailsSaysTheFailureAndNoNameToSet(t *testing.T) {
	t.Parallel()
	failed := errors.New("git config could not be read (run r1): signal: killed")
	j, code := noOneRun(t, failed, nil)
	if code != exit.Failed || j.sc.closing() != model.Failed || !strings.Contains(j.told(), failed.Error()) || strings.Contains(j.told(), "user.name") {
		t.Errorf("exit %d, want failed, %q and no name to set:\n%s", code, failed, j.told())
	}
	if next := strings.Join(lastNext(t, j), ""); next != "" {
		t.Errorf("the closing word gives the line %q, want none", next)
	}
	var out strings.Builder
	_, code = noOneRun(t, failed, &out)
	if a := answered(t, out.String()); code != exit.Failed || a.Next != "" || strings.Contains(out.String(), "user.name") {
		t.Errorf("exit %d, want failed and no line to type:\n%s", code, out.String())
	}
}

// noOneRun retires the stored rule with --apply under a git that answers err to
// who makes the change, as --json into out when it is given. The rules must
// stay as they were.
func noOneRun(t *testing.T, err error, out *strings.Builder) (*journalProcess, int) {
	t.Helper()
	args := []string{"retire", "go.style.1", "--apply"}
	if out != nil {
		args = append(args, "--json")
	}
	j := ruleStoreRun(t, args...)
	j.p.History = func(string) (port.History, error) { return noOne{j.p.World.History, err}, nil }
	if out != nil {
		j.p.Stdout = out
	}
	code := j.run()
	if rules, _ := j.sc.out.File(j.root, "rules.jsonl"); rules != storedRule {
		t.Errorf("rules.jsonl changed:\n%s", rules)
	}
	return j, code
}

// lastNext is the lines the last screen's closing word gives to type.
func lastNext(t *testing.T, j *journalProcess) []string {
	t.Helper()
	blocks := j.sc.out.Shown[len(j.sc.out.Shown)-1].Blocks()
	c, ok := blocks[len(blocks)-1].(model.Closing)
	if !ok {
		t.Fatalf("the last screen ends on %T, not a closing word", blocks[len(blocks)-1])
	}
	return c.Next()
}
