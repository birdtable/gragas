package archive_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/archive"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         *model.ArchiveRulebook
	confirmed   string
}

func (s *session) Archive(_ context.Context, _ kit.Cmd, r model.ArchiveRulebook, confirmed string) int {
	s.got, s.confirmed = &r, confirmed
	return 0
}

func (s *session) Exit(int) error { return nil }

func exec(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := archive.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(context.Background())
}

// TestArchiveHandsTheRunTheSuccessorAndTheName: the successor and --confirm
// each land where the run reads them, and a --confirm not given is empty, so
// the run asks or declines.
// Risk: the successor read as the name confirmed, so a dry run confirms itself.
func TestArchiveHandsTheRunTheSuccessorAndTheName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args      []string
		confirmed string
	}{
		"with --confirm": {[]string{"team-rules", "--confirm", "old-rules"}, "old-rules"},
		"without it":     {[]string{"team-rules"}, ""},
	} {
		s := &session{}
		if err := exec(t, s, c.args...); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := (model.ArchiveRulebook{Successor: "team-rules"}); s.got == nil || *s.got != want || s.confirmed != c.confirmed {
			t.Errorf("%s: %q handed %+v confirmed %q, want %+v confirmed %q", name, c.args, s.got, s.confirmed, want, c.confirmed)
		}
	}
}

// TestArchiveTakesOneSuccessor: no successor, or two, is a usage error and the
// run is never reached.
// Risk: a rulebook archived with nowhere to go, or a second word dropped.
func TestArchiveTakesOneSuccessor(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"team-rules", "other-rules"}} {
		s := &session{}
		if err := exec(t, s, args...); err == nil || s.got != nil {
			t.Errorf("archive %q: err %v, run reached %v; want a usage error and no run", args, err, s.got != nil)
		}
	}
}
