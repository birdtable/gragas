package release_test

import (
	"context"
	"os"
	"reflect"
	"slices"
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
	tagged      []string
}

func (s *session) Release(_ context.Context, _ kit.Cmd, req model.ReleaseRequest) int {
	s.ran, s.req = true, req
	return 0
}

func (s *session) ReleaseTag(_ context.Context, _ kit.Cmd, folder string) int {
	s.tagged = append(s.tagged, folder)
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

// TestReleaseHandsTheRunItsRequest: --releases, --previous, --package, each
// --checker and --go-analyzers reach the run as given, and a word is
// refused. Risk: a flag wired to nothing, so an owner input is left out of
// the folder and the fingerprint without a word.
func TestReleaseHandsTheRunItsRequest(t *testing.T) {
	t.Parallel()
	s := &session{}
	err := exec(t, s, "--releases", "../releases", "--previous", "../releases/1.3.0", "--package", "dist/package.json",
		"--checker", "house=dist/house", "--checker", "other=dist/other", "--go-analyzers", "analyzers", "--apply")
	if err != nil || !s.ran {
		t.Fatalf("err %v, ran %v", err, s.ran)
	}
	want := model.ReleaseRequest{Releases: "../releases", Previous: "../releases/1.3.0", Package: "dist/package.json",
		Checkers: []string{"house=dist/house", "other=dist/other"}, GoAnalyzers: "analyzers"}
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

// TestReleaseTagHandsTheRunItsOneFolder: release tag takes the one folder
// it tags, and no other word; release alone tags nothing. Risk: a folder
// word dropped, so a run tags what the person did not name.
func TestReleaseTagHandsTheRunItsOneFolder(t *testing.T) {
	t.Parallel()
	s := &session{}
	if err := exec(t, s, "tag", "../releases/1.4.0", "--apply"); err != nil || s.ran {
		t.Fatalf("err %v, release ran %v", err, s.ran)
	}
	if !reflect.DeepEqual(s.tagged, []string{"../releases/1.4.0"}) {
		t.Errorf("tagged %v; want the one folder named", s.tagged)
	}
	for _, args := range [][]string{{"tag"}, {"tag", "a", "b"}} {
		other := &session{}
		if err := exec(t, other, args...); err == nil || len(other.tagged) != 0 {
			t.Errorf("%v: err %v, tagged %v; want it refused before the run", args, err, other.tagged)
		}
	}
}

// TestReleaseTagWritesOnlyWithApply: the mode writes with --apply alone, as
// its command says.
func TestReleaseTagWritesOnlyWithApply(t *testing.T) {
	t.Parallel()
	c := release.New(&session{})
	tag, _, err := c.Find([]string{"tag"})
	if err != nil || tag == c {
		t.Fatalf("release has no tag mode: %v", err)
	}
	if tag.Annotations[kit.Writes] != "with --apply" || tag.Flags().Lookup("apply") == nil {
		t.Errorf("annotations %v: want it to write with --apply alone", tag.Annotations)
	}
	if !slices.Contains(release.Row().Then, "tag") {
		t.Errorf("the row's modes are %v; want tag among them", release.Row().Then)
	}
}
