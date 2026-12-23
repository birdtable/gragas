package explorer_test

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/explorer"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// session answers an export with what it was given, and keeps how the run
// ended.
type session struct {
	kit.Session // every other method is the run's, which these tests never reach
	got         model.ExplorerExport
	err         error
	asked       []string
	ended       []kit.Ending
}

func (s *session) ExplorerExport(_ context.Context, packaging, out string) (model.ExplorerExport, error) {
	s.asked = append(s.asked, packaging+" "+out)
	return s.got, s.err
}

func (s *session) End(e kit.Ending) int {
	s.ended = append(s.ended, e)
	return 0
}

func (s *session) Exit(int) error { return nil }
func (s *session) JSON() bool     { return false }

// end runs explorer with args and returns the one ending of the run.
func end(t *testing.T, s *session, args ...string) kit.Ending {
	t.Helper()
	c := explorer.New(s)
	c.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for a nil list
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(s.ended) != 1 {
		t.Fatalf("%v ended %d times, want once: %+v", args, len(s.ended), s.ended)
	}
	return s.ended[0]
}

// whole is a command line with both of its flags.
func whole() []string { return []string{"--packaging", "standalone", "--out", "site"} }

// TestExplorerWithoutItsTwoFlagsIsUsage: without --packaging or --out the run
// ends as usage and no export is asked for.
func TestExplorerWithoutItsTwoFlagsIsUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"--out", "site"}, {"--packaging", "standalone"}} {
		s := &session{}
		if got := end(t, s, args...); got.Word != model.Usage || len(s.asked) != 0 {
			t.Errorf("%v: ended %s, asked %v; want %s and no export", args, got.Word, s.asked, model.Usage)
		}
	}
}

// TestExplorerWithAnUnknownPackagingIsUsage: a packaging the core refuses ends
// the run as usage.
func TestExplorerWithAnUnknownPackagingIsUsage(t *testing.T) {
	t.Parallel()
	refused := fmt.Errorf("%w: book", coreapi.ErrPackaging)
	if got := end(t, &session{err: refused}, whole()...); got.Word != model.Usage || got.What != refused.Error() {
		t.Errorf("ended %s %q, want %s %q", got.Word, got.What, model.Usage, refused)
	}
}

// TestExplorerSaysWhatItWroteAndReplaced: a write ends as done with the count
// of files and which rules the page shows, and lists an edited file that was
// replaced. Risk: a file edited by hand is replaced and the run does not name
// it, or working files are taken for a release.
func TestExplorerSaysWhatItWroteAndReplaced(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		got  model.ExplorerExport
		what string
		lead []model.Block
	}{
		"working files": {
			model.ExplorerExport{Word: model.Done, Written: []string{"a", "b"}, Edited: []string{"a"}},
			"2 files written, 0 removed; the page shows the rules of the working files, unreleased",
			[]model.Block{model.Heading{Text: "Replaced, though edited by hand"}, model.List{Items: []string{"a"}}},
		},
		"data over the inline limit": {
			model.ExplorerExport{Word: model.Done, Written: []string{"a"}, OverInline: true},
			"1 file written, 0 removed; the page shows the rules of the working files, unreleased",
			[]model.Block{model.Note{Text: "The page holds more than 8 MiB of data: --packaging iframe or element keeps it beside the page"}},
		},
		"data over the inline limit, with a report": {
			model.ExplorerExport{Word: model.Done, Written: []string{"a"}, OverInline: true, Report: true},
			"1 file written, 0 removed; the page shows the rules of the working files, unreleased, with the project's report",
			[]model.Block{model.Note{Text: "The page holds more than 8 MiB of data: --packaging iframe or element keeps the rows beside the page, and leaves the report out"}},
		},
		"a release": {
			model.ExplorerExport{Word: model.Done, Written: []string{"a"}, Released: true, Version: "v1.2.3"},
			"1 file written, 0 removed; the page shows the rules of the pinned release v1.2.3",
			nil,
		},
	} {
		got := end(t, &session{got: c.got}, whole()...)
		if got.Word != model.Done || got.What != c.what || !reflect.DeepEqual(got.Lead, c.lead) {
			t.Errorf("%s: ended %s %q with %+v, want %s %q with %+v", name, got.Word, got.What, got.Lead, model.Done, c.what, c.lead)
		}
	}
}
