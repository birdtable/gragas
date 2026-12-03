package prove_test

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/prove"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps the request the run was handed, and proves nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	ran         bool
	req         model.ProveRequest
}

func (s *session) Prove(_ context.Context, _ kit.Cmd, req model.ProveRequest) int {
	s.ran, s.req = true, req
	return 0
}

func (s *session) Exit(int) error { return nil }

func exec(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := prove.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(context.Background())
}

// TestProveHandsTheRunItsRequest: the words, --rerun, --level and --show
// reach the run, and a bare prove is isolated, not forced, not a show, with
// no words. Risk: a flag wired to nothing, so --rerun keeps fresh cells.
func TestProveHandsTheRunItsRequest(t *testing.T) {
	t.Parallel()
	bare := &session{}
	if err := exec(t, bare); err != nil || !bare.ran {
		t.Fatalf("bare: err %v, ran %v", err, bare.ran)
	}
	if len(bare.req.Only) != 0 || bare.req.Level != model.Isolated || bare.req.Force || bare.req.Show {
		t.Errorf("bare prove handed %+v, want isolated, no words, not forced, not a show", bare.req)
	}
	s := &session{}
	if err := exec(t, s, "go.errors", "go.errors.1", "--rerun", "--level", "sandboxed"); err != nil || !s.ran {
		t.Fatalf("err %v, ran %v", err, s.ran)
	}
	if !slices.Equal(s.req.Only, []string{"go.errors", "go.errors.1"}) || !s.req.Force || s.req.Level != model.Sandboxed {
		t.Errorf("handed %+v, want the two words, forced and sandboxed", s.req)
	}
	show := &session{}
	if err := exec(t, show, "--show"); err != nil || !show.req.Show {
		t.Errorf("--show: err %v, handed %+v", err, show.req)
	}
}

// TestProveHandsALevelAsTyped: a level the command does not know reaches the
// run as typed, which ends usage on it with the help line; the command itself
// refuses nothing by a cobra error. Risk: a bad level dropped to isolated.
func TestProveHandsALevelAsTyped(t *testing.T) {
	t.Parallel()
	s := &session{}
	if err := exec(t, s, "--level", "pair"); err != nil || s.req.Level != "pair" {
		t.Errorf("err %v, handed %+v, want level pair as typed", err, s.req)
	}
}

// TestShowTakesNoApplyAndNoRerun: --show runs nothing, so it is refused
// beside --apply or --rerun. Planted failure: the exclusion dropped.
func TestShowTakesNoApplyAndNoRerun(t *testing.T) {
	t.Parallel()
	for _, other := range []string{"--apply", "--rerun"} {
		s := &session{}
		if err := exec(t, s, "--show", other); err == nil || s.ran {
			t.Errorf("--show %s: err %v, ran %v, want refused", other, err, s.ran)
		}
	}
}

// TestProveWritesOnlyWithApply: the command carries the writes annotation and
// takes --apply (cli.commands.1). Risk: a writer that is not gated.
func TestProveWritesOnlyWithApply(t *testing.T) {
	t.Parallel()
	c := prove.New(&session{})
	if got := c.Annotations["writes"]; got != "with --apply" {
		t.Errorf("writes annotation %q, want %q", got, "with --apply")
	}
	if c.Flags().Lookup("apply") == nil {
		t.Error("prove takes no --apply")
	}
}

// TestTheRowNamesEveryExit: prove ends done, findings, declined (the dry
// run), not ready and busy, so the row lists them. Planted failure: the row
// drops one.
func TestTheRowNamesEveryExit(t *testing.T) {
	t.Parallel()
	row := prove.Row()
	for _, w := range []model.Word{model.Done, model.Findings, model.Declined, model.NotReady, model.Busy} {
		if !slices.Contains(row.Exits, w) {
			t.Errorf("the row's closing words %v leave out %s", row.Exits, w)
		}
	}
}
