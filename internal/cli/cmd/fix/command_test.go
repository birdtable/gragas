package fix_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/fix"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps the picks fix hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         []string
	ran         bool
}

func (s *session) Fix(_ context.Context, _ kit.Cmd, picks []string) int {
	s.got, s.ran = picks, true
	return 0
}

func (s *session) Exit(int) error { return nil }

// TestFixHandsTheRunEachPickInOrder: every --pick reaches the run as given and
// in the order given, and a bare fix hands none, for the run to ask or, off a
// terminal, to print the help. Risk: a pick dropped or reordered between the
// line a person types and the line the history records.
func TestFixHandsTheRunEachPickInOrder(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args, want []string
	}{
		{[]string{"--pick", "go.errors.1:renumber", "--pick", "go.errors.2:cite=effective-go"}, []string{"go.errors.1:renumber", "go.errors.2:cite=effective-go"}},
		{[]string{}, nil},
	} {
		s := &session{}
		c := fix.New(s)
		c.SetArgs(tc.args) // never nil: cobra reads os.Args for a nil list
		c.SilenceUsage, c.SilenceErrors = true, true
		if err := c.ExecuteContext(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !s.ran || !slices.Equal(s.got, tc.want) {
			t.Errorf("fix %v handed %q (ran %v), want %q", tc.args, s.got, s.ran, tc.want)
		}
	}
	if c := fix.New(&session{}); c.Args(c, []string{"go.errors.1"}) == nil {
		t.Error("fix took a word that is not a flag")
	}
}
