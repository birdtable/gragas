package leave_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/leave"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	ran, keep   bool
}

func (s *session) Leave(_ context.Context, _ kit.Cmd, keep bool) int {
	s.ran, s.keep = true, keep
	return 0
}

func (s *session) Exit(int) error { return nil }

// TestLeaveHandsTheRunWhetherToKeepTheSettings: the settings are kept only
// where the flag is given, and a word after the command, which could be meant
// as a folder to leave, is refused before the run.
// Risk: a folder named and another one left.
func TestLeaveHandsTheRunWhetherToKeepTheSettings(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args      []string
		ran, keep bool
	}{
		"bare":            {args: []string{}, ran: true},
		"--apply":         {args: []string{"--apply"}, ran: true},
		"--keep-settings": {args: []string{"--keep-settings"}, ran: true, keep: true},
		"a folder named":  {args: []string{"web", "--apply"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := &session{}
			cmd := leave.New(s)
			cmd.SetArgs(c.args)
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			err := cmd.ExecuteContext(t.Context())
			if s.ran != c.ran || s.keep != c.keep || (err == nil) != c.ran {
				t.Errorf("the run was reached %t with keep %t, %v; want %t with %t", s.ran, s.keep, err, c.ran, c.keep)
			}
		})
	}
}
