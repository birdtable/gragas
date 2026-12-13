package release_test

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/release"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session keeps the request the run was handed, and releases nothing.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	ran         bool
	req         model.ReleaseRequest
}

func (s *session) Release(_ context.Context, _ kit.Cmd, req model.ReleaseRequest) int {
	s.ran, s.req = true, req
	return 0
}

func (s *session) Exit(int) error { return nil }

func exec(t *testing.T, s *session, args ...string) error {
	t.Helper()
	c := release.New(s)
	c.SetArgs(args) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SilenceUsage, c.SilenceErrors = true, true
	return c.ExecuteContext(context.Background())
}

// TestReleaseHandsTheRunItsRequest: --out, --previous, --package, each
// --checker and --go-analyzers reach the run as given, and a word is
// refused. Risk: a flag wired to nothing, so an owner input is left out of
// the folder and the fingerprint without a word.
func TestReleaseHandsTheRunItsRequest(t *testing.T) {
	t.Parallel()
	s := &session{}
	err := exec(t, s, "--out", "../releases", "--previous", "../releases/1.3.0", "--package", "dist/package.json",
		"--checker", "house-eslint=dist/eslint", "--checker", "other=dist/other", "--go-analyzers", "analyzers", "--apply")
	if err != nil || !s.ran {
		t.Fatalf("err %v, ran %v", err, s.ran)
	}
	want := model.ReleaseRequest{Out: "../releases", Previous: "../releases/1.3.0", Package: "dist/package.json",
		Checkers: []string{"house-eslint=dist/eslint", "other=dist/other"}, GoAnalyzers: "analyzers"}
	if !reflect.DeepEqual(s.req, want) {
		t.Errorf("handed %+v, want %+v", s.req, want)
	}
	word := &session{}
	if err := exec(t, word, "1.4.0"); err == nil || word.ran {
		t.Errorf("a word: err %v, ran %v; want it refused before the run", err, word.ran)
	}
}

// TestReleaseRowSaysItWritesOnlyWithApply: the row ends in a plan, its
// JSON is a plan, and the command writes only with --apply.
func TestReleaseRowSaysItWritesOnlyWithApply(t *testing.T) {
	t.Parallel()
	row := release.Row()
	if row.Ends != kit.EndsPlan || row.JSONKind != "plan" || row.Context != kit.InRulebook {
		t.Errorf("row %+v: want a rulebook command that ends in a plan", row)
	}
	c := release.New(&session{})
	if c.Annotations["writes"] != "with --apply" || c.Flags().Lookup("apply") == nil {
		t.Errorf("annotations %v: want it to write with --apply alone", c.Annotations)
	}
}
