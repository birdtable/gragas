package root

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPreferAndChooseAreReadFromTheLine: --prefer stays in its order, --choose
// is a rulebook, a rule and what follows the second colon, colons and all, and
// one that lacks a part is an error. Risk: a choice is read as another's, or a
// reason is cut.
func TestPreferAndChooseAreReadFromTheLine(t *testing.T) {
	t.Parallel()
	read := func(args ...string) (*coreapi.BookAnswers, error) {
		cmd := &cobra.Command{}
		cmd.Flags().StringArray("prefer", nil, "")
		cmd.Flags().StringArray("choose", nil, "")
		if err := cmd.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		return (&session{json: true}).bookAnswers(cmd)
	}
	got, err := read("--prefer", "two", "--prefer", "one", "--choose", "one:a.1", "--choose", "two:two:a.2")
	if err != nil || !slices.Equal(got.Prefer, []string{"two", "one"}) || got.Ask != nil ||
		!slices.Equal(got.Choose, []coreapi.BookChoice{{Book: "one", Rule: "a.1"}, {Book: "two", Rule: "two", Reason: "a.2"}}) {
		t.Errorf("read %+v, %v", got, err)
	}
	got, err = read("--choose", "one:a.1:see: the note")
	if err != nil || got.Choose[0].Reason != "see: the note" {
		t.Errorf("read %+v, %v", got, err)
	}
	for _, bad := range []string{"one", "one:", ":a.1"} {
		if _, err := read("--choose", bad); err == nil || !strings.Contains(err.Error(), "<rulebook>:<rule>") {
			t.Errorf("--choose %q is read with %v", bad, err)
		}
	}
}

// TestTheQuestionAtATerminalWantsAReasonForTheLooserValue: the question names
// both rulebooks and their values, a named one is chosen, a looser value only
// with a reason, and anything else leaves it open. Risk: an empty line at a
// prompt loosens the project.
func TestTheQuestionAtATerminalWantsAReasonForTheLooserValue(t *testing.T) {
	t.Parallel()
	q := coreapi.BookQuestion{Tool: "tool", Key: "max", Sides: []coreapi.BookSide{
		{Book: "one", Value: "5", Rule: "a.1"}, {Book: "two", Value: "9", Rule: "two:a.1", Looser: true},
	}}
	for name, c := range map[string]struct {
		answers []string
		want    coreapi.BookChoice
		asked   int
	}{
		"the stricter":            {[]string{"one"}, coreapi.BookChoice{Book: "one", Rule: "a.1"}, 1},
		"the looser, with reason": {[]string{"two", "we need it"}, coreapi.BookChoice{Book: "two", Rule: "two:a.1", Reason: "we need it"}, 2},
		"the looser, no reason":   {[]string{"two", " "}, coreapi.BookChoice{}, 2},
		"nothing":                 {[]string{""}, coreapi.BookChoice{}, 1},
		"another word":            {[]string{"yes"}, coreapi.BookChoice{}, 1},
		"unranked and looser":     {[]string{"two", "we need it"}, coreapi.BookChoice{Book: "two", Rule: "two:a.1", Reason: "we need it"}, 2},
	} {
		q.Unranked = strings.HasPrefix(name, "unranked")
		j := newJournal(t, nil, "upgrade")
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: c.answers})
		got, err := (&session{p: j.p}).askBook(context.Background(), q)
		if err != nil || got != c.want || len(j.sc.out.Asked) != c.asked {
			t.Errorf("%s: chose %+v, %v, after %d questions", name, got, err, len(j.sc.out.Asked))
			continue
		}
		if first := j.sc.out.Asked[0]; !strings.Contains(first, "one has 5 (rule a.1)") || !strings.Contains(first, "two has 9 (rule two:a.1)") || strings.Contains(first, "which is looser") == q.Unranked {
			t.Errorf("%s: asked %q", name, first)
		}
	}
}
