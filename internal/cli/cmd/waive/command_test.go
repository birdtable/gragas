package waive_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/waive"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         *model.WaiveRule
}

func (s *session) Waive(_ context.Context, _ kit.Cmd, r model.WaiveRule) int {
	s.got = &r
	return 0
}

func (s *session) Exit(int) error { return nil }

// TestWaiveHandsTheRunEveryFieldOfTheWaiver: the rule and each flag land in
// the field of the request the core reads, and a rule not given is refused
// before the run. Risk: a flag read into the wrong field, so a waiver
// records the owner as its kind.
func TestWaiveHandsTheRunEveryFieldOfTheWaiver(t *testing.T) {
	t.Parallel()
	s := &session{}
	c := waive.New(s)
	c.SetArgs([]string{"go.errors.1", "--path", "internal/legacy", "--reason", "old code", "--waiver-kind", "legacy",
		"--waiver-owner", "team-a", "--expiry", "2027-01-31", "--ticket", "T-1"})
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := model.WaiveRule{Rule: "go.errors.1", Path: "internal/legacy", Reason: "old code", Kind: model.WaiverLegacy,
		Owner: "team-a", Expiry: "2027-01-31", Ticket: "T-1"}
	if s.got == nil || *s.got != want {
		t.Fatalf("the run got %+v, want %+v", s.got, want)
	}
	none := &session{}
	c = waive.New(none)
	c.SetArgs([]string{}) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(context.Background()); err == nil || none.got != nil {
		t.Errorf("no rule: %v, the run got %+v; want a refusal before the run", err, none.got)
	}
}
