package plan_test

import (
	"context"
	"os"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/cmd/plan"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps the release plan was asked about and the code the run left with.
type session struct {
	kit.Session // every other method is the run's, which this test never reaches
	to          string
	rulebook    string
	left        int
}

func (s *session) WouldChange(_ context.Context, cmd kit.Cmd) int {
	if c, ok := cmd.(*cobra.Command); ok {
		s.to, _ = c.Flags().GetString("to")
		s.rulebook, _ = c.Flags().GetString("rulebook")
	}
	return 7
}

func (s *session) Exit(code int) error {
	s.left = code
	return nil
}

// TestPlanHandsItsReleaseToTheRunAndLeavesWithItsCode: plan reaches the run
// with the release --to names and the rulebook --rulebook names, none without them, and ends as the run does.
// Risk: a release that is named is not the one planned.
func TestPlanHandsItsReleaseToTheRunAndLeavesWithItsCode(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		to   string
		book string
	}{
		"a release":  {args: []string{"--to", "1.2.0"}, to: "1.2.0"},
		"no release": {args: []string{}},
		"a rulebook": {args: []string{"--rulebook", "second"}, book: "second"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &session{to: "not asked"}
			cmd := plan.New(s)
			cmd.SetArgs(c.args)
			if err := cmd.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			if s.to != c.to || s.rulebook != c.book || s.left != 7 {
				t.Errorf("asked about %q of %q and left with %d, want %q of %q and 7", s.to, s.rulebook, s.left, c.to, c.book)
			}
		})
	}
}
