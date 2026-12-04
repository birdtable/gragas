package withdraw_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/withdraw"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         *model.WithdrawRelease
	confirmed   string
}

func (s *session) Withdraw(_ context.Context, _ kit.Cmd, r model.WithdrawRelease, confirmed string) int {
	s.got, s.confirmed = &r, confirmed
	return 0
}

func (s *session) Exit(int) error { return nil }

func exec(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := withdraw.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(context.Background())
}

// TestWithdrawHandsTheRunTheReleaseTheReasonAndTheName: the release, the
// reason and --confirm each land where the run reads them, and a --confirm not
// given is empty, so the run asks or declines.
// Risk: --confirm read as the release, so a dry run of 1.1.0 confirms itself.
func TestWithdrawHandsTheRunTheReleaseTheReasonAndTheName(t *testing.T) {
	t.Parallel()
	s := &session{}
	if err := exec(t, s, "1.1.0", "--reason", "rule 12 blocks every merge", "--confirm", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	want := model.WithdrawRelease{Release: "1.1.0", Reason: "rule 12 blocks every merge"}
	if s.got == nil || *s.got != want || s.confirmed != "1.0.0" {
		t.Fatalf("handed %+v confirmed %q, want %+v confirmed %q", s.got, s.confirmed, want, "1.0.0")
	}
	s = &session{}
	if err := exec(t, s, "1.1.0"); err != nil {
		t.Fatal(err)
	}
	if s.got == nil || s.got.Reason != "" || s.confirmed != "" {
		t.Fatalf("with no flags handed %+v confirmed %q, want both empty", s.got, s.confirmed)
	}
}

// TestWithdrawTakesOneRelease: no release, or two, is a usage error and the
// run is never reached.
// Risk: a second word taken as the reason, or dropped.
func TestWithdrawTakesOneRelease(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"1.1.0", "1.2.0"}} {
		s := &session{}
		if err := exec(t, s, args...); err == nil || s.got != nil {
			t.Errorf("withdraw %q: err %v, run reached %v; want a usage error and no run", args, err, s.got != nil)
		}
	}
}
