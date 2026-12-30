package baseline_test

import (
	"context"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/baseline"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// session keeps what the command hands the run, and plans nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         *model.CountBaseline
}

func (s *session) Baseline(_ context.Context, _ kit.Cmd, r model.CountBaseline) int {
	s.got = &r
	return 0
}

func (s *session) Exit(int) error { return nil }

// run is the baseline command over args, and what it handed the run.
func run(t *testing.T, args ...string) (*model.CountBaseline, error) {
	t.Helper()
	s := &session{}
	c := baseline.New(s)
	c.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	err := c.ExecuteContext(context.Background())
	return s.got, err
}

// TestBaselineHandsTheRunEveryFieldAndWhetherACountWasGiven: the id and each
// flag land in the field of the request the core reads; --count 0 is a count
// given, and no --count is none, so a lowering to zero is never read as a
// request that asks nothing. An id not given is refused before the run.
// Risk: a count of zero taken as no count, so a baseline is never closed, or
// a flag read into the wrong field.
func TestBaselineHandsTheRunEveryFieldAndWhetherACountWasGiven(t *testing.T) {
	t.Parallel()
	got, err := run(t, "legacy-errors", "--rule", "go.errors.1", "--tool", "linter", "--count", "12",
		"--baseline-owner", "team-a", "--zero-by", "2027-06-30", "--ticket", "acme/api#12")
	want := model.CountBaseline{ID: "legacy-errors", Rule: "go.errors.1", Tool: "linter", Count: 12, Counted: true,
		Owner: "team-a", ZeroBy: "2027-06-30", Ticket: "acme/api#12"}
	if err != nil || got == nil || *got != want {
		t.Fatalf("the run got %+v, %v; want %+v", got, err, want)
	}
	if got, err := run(t, "legacy-errors", "--count", "0"); err != nil || got == nil || !got.Counted || got.Count != 0 {
		t.Errorf("--count 0: the run got %+v, %v; want a count of 0 given", got, err)
	}
	if got, err := run(t, "legacy-errors", "--baseline-owner", "team-b"); err != nil || got == nil || got.Counted {
		t.Errorf("no --count: the run got %+v, %v; want no count given", got, err)
	}
	if got, err := run(t); err == nil || got != nil {
		t.Errorf("no id: %v, the run got %+v; want a refusal before the run", err, got)
	}
}
