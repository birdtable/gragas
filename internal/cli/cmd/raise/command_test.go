package raise_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/cmd/raise"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// ended is the code the command ended its run with.
type ended int

func (e ended) Error() string { return fmt.Sprintf("exit %d", int(e)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	rules       []string
	apply       bool
	code        int
}

func (s *session) Raise(_ context.Context, cmd kit.Cmd, rule string) int {
	s.rules = append(s.rules, rule)
	if c, ok := cmd.(*cobra.Command); ok {
		s.apply, _ = c.Flags().GetBool("apply")
	}
	return s.code
}

func (*session) Exit(code int) error {
	if code == exit.Done {
		return nil
	}
	return ended(code)
}

// run is the raise command over args in s.
func run(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := raise.New(s)
	c.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(t.Context())
}

// TestRaiseHandsTheRunOneRuleAndWhetherToWrite: the rule reaches the run as it
// was typed, and --apply only where it was given. No rule, a second rule and a
// flag raise doesn't have are refused before the run.
// Risk: a plan that writes unasked, or a second rule dropped in silence.
// Planted failure: the command takes any number of words.
func TestRaiseHandsTheRunOneRuleAndWhetherToWrite(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args  []string
		rule  string // "" where the run is never reached
		apply bool
	}{
		"a rule":                  {args: []string{"std.errors.2"}, rule: "std.errors.2"},
		"a rule, --apply":         {args: []string{"std.errors.2", "--apply"}, rule: "std.errors.2", apply: true},
		"--apply before the rule": {args: []string{"--apply", "std.errors.2"}, rule: "std.errors.2", apply: true},
		"an alias":                {args: []string{"No-Bare-Errors"}, rule: "No-Bare-Errors"},
		"no rule":                 {args: []string{"--apply"}},
		"a second rule":           {args: []string{"std.errors.1", "std.errors.2", "--apply"}},
		"a flag it doesn't have":  {args: []string{"std.errors.2", "--all"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &session{}
			err := run(t, s, c.args...)
			if c.rule == "" {
				if err == nil || len(s.rules) != 0 {
					t.Fatalf("%q: %v, the run got %q; want a refusal before the run", c.args, err, s.rules)
				}
				return
			}
			if err != nil || len(s.rules) != 1 || s.rules[0] != c.rule || s.apply != c.apply {
				t.Errorf("%q: %v, the run got %q with apply %t; want %q with %t", c.args, err, s.rules, s.apply, c.rule, c.apply)
			}
		})
	}
}

// TestRaiseEndsAsItsRunEnded: the code the run came to is the command's.
// Risk: a refused raise that a script reads as done. Planted failure: the
// command drops the run's code.
func TestRaiseEndsAsItsRunEnded(t *testing.T) {
	t.Parallel()
	if err := run(t, &session{code: exit.Done}, "std.errors.2"); err != nil {
		t.Errorf("a run that ended done: the command answered %v", err)
	}
	var got ended
	if err := run(t, &session{code: exit.Refused}, "std.errors.2"); !errors.As(err, &got) || int(got) != exit.Refused {
		t.Errorf("a run that was refused: the command answered %v, want exit %d", err, exit.Refused)
	}
}
