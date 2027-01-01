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
	got         *model.CountReport
	check       bool
}

func (s *session) Raise(context.Context, kit.Cmd, string) int { return 0 }

func (s *session) Baseline(_ context.Context, _ kit.Cmd, r model.CountReport, check bool) int {
	s.got, s.check = &r, check
	return 0
}

func (s *session) Exit(int) error { return nil }

// run is the baseline command over args, and what it handed the run.
func run(t *testing.T, args ...string) (*model.CountReport, bool, error) {
	t.Helper()
	s := &session{}
	c := baseline.New(s)
	c.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	err := c.ExecuteContext(context.Background())
	return s.got, s.check, err
}

// TestBaselineHandsTheRunTheReportAndEachFlag: the report and each flag land
// in the field of the request the core reads. No report, and --check with a
// flag that writes or takes rows in, are refused before the run.
// Risk: a check that writes, or a flag read into the wrong field.
func TestBaselineHandsTheRunTheReportAndEachFlag(t *testing.T) {
	t.Parallel()
	got, check, err := run(t, "report.json", "--tool", "linter", "--new-rules", "--moved",
		"--findings-owner", "ana", "--ticket", "acme/app#1", "--zero-by", "v1")
	want := model.CountReport{Name: "report.json", Tool: "linter", NewRules: true, Moved: true, Owner: "ana", Ticket: "acme/app#1", ZeroBy: "v1"}
	if err != nil || got == nil || *got != want || check {
		t.Fatalf("the run got %+v, check %t, %v; want %+v", got, check, err, want)
	}
	if got, check, err := run(t, "report.json", "--check"); err != nil || got == nil || !check {
		t.Errorf("--check: the run got %+v, check %t, %v", got, check, err)
	}
	for _, args := range [][]string{{}, {"report.json", "--check", "--apply"},
		{"report.json", "--check", "--new-rules"}, {"report.json", "--check", "--moved"},
		{"report.json", "--findings-owner", "ana"}, {"report.json", "--check", "--findings-owner", "ana", "--ticket", "acme/app#1", "--zero-by", "v1"}} {
		if got, _, err := run(t, args...); err == nil || got != nil {
			t.Errorf("%q: %v, the run got %+v; want a refusal before the run", args, err, got)
		}
	}
}
