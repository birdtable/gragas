package query

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// session keeps the query it was handed and how the run ended.
type session struct {
	kit.Session  // every other method is the run's, which these tests never reach
	book, pinned bool
	stdin        []string
	err          error
	asked        model.QueryAsk
	of           string
	end          kit.Ending
}

func (s *session) HoldsRulebook(context.Context) (bool, error) { return s.book, nil }
func (s *session) HoldsPin(context.Context) (bool, error)      { return s.pinned, nil }

func (s *session) Query(_ context.Context, q model.QueryAsk) (model.QueryAnswer, error) {
	s.asked, s.of = q, "rulebook"
	return model.QueryAnswer{}, s.err
}

func (s *session) QueryProject(_ context.Context, q model.QueryAsk) (model.QueryAnswer, error) {
	s.asked, s.of = q, "project"
	return model.QueryAnswer{}, s.err
}

func (s *session) QueryPaths(context.Context) ([]string, error) { return s.stdin, nil }
func (s *session) End(e kit.Ending) int                         { s.end = e; return 1 }
func (s *session) Exit(int) error                               { return nil }

func (s *session) Line([]string) (string, error) { return "", errors.New("no line") }

func exec(t *testing.T, s *session, args ...string) {
	t.Helper()
	c := New(s)
	c.SetArgs(args)
	c.SilenceUsage, c.SilenceErrors = true, true
	if err := c.ExecuteContext(t.Context()); err != nil {
		t.Fatalf("query %q: %v", args, err)
	}
}

// refusing is a session whose store runs nothing, so a run ends on what it asked.
func refusing() *session {
	return &session{book: true, err: &coreapi.QueryRefused{Msg: "not run"}}
}

// TestAQueryHandsOnItsFlagsAsTheyWereTyped: each --file, the lines of standard
// input after them, and each --param reach the core as they were typed; an
// empty path is one path, and no flag is no list.
// Risk: a value lost on the way, so a query is answered about other files.
func TestAQueryHandsOnItsFlagsAsTheyWereTyped(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args  []string
		stdin []string
		want  model.QueryAsk
	}{
		"no flag":       {[]string{"SELECT 1"}, nil, model.QueryAsk{SQL: "SELECT 1"}},
		"an empty path": {[]string{"SELECT 1", "--file", ""}, nil, model.QueryAsk{SQL: "SELECT 1", Files: []string{""}}},
		"a comma and a quote": {[]string{"SELECT 1", "--file", `a,"b`, "--param", "x=1,2=3"}, nil,
			model.QueryAsk{SQL: "SELECT 1", Files: []string{`a,"b`}, Params: []model.QueryParam{{Name: "x", Value: "1,2=3"}}}},
		"files and standard input": {[]string{"SELECT 1", "--files-from", "-", "--file", "a.go"}, []string{"b.go", ""},
			model.QueryAsk{SQL: "SELECT 1", Files: []string{"a.go", "b.go", ""}}},
		"no line on standard input": {[]string{"SELECT 1", "--files-from", "-"}, []string{}, model.QueryAsk{SQL: "SELECT 1", Files: []string{}}},
	} {
		s := refusing()
		s.stdin = c.stdin
		exec(t, s, c.args...)
		if !reflect.DeepEqual(s.asked, c.want) {
			t.Errorf("%s: asked %#v, want %#v", name, s.asked, c.want)
		}
	}
}

// TestAQueryEndsOnTheWordOfItsError: a line typed wrong ends usage and asks
// nothing, and each error of the core ends on its own word.
// Risk: a refusal that ends done or failed, so a script goes on.
func TestAQueryEndsOnTheWordOfItsError(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		err  error
		args []string
		of   string
		want model.Word
	}{
		"a param with no name":      {nil, []string{"SELECT 1", "--param", "=1"}, "", model.Usage},
		"an empty param":            {nil, []string{"SELECT 1", "--param", ""}, "", model.Usage},
		"a param given twice":       {nil, []string{"SELECT 1", "--param", "a=1", "--param", "a=2"}, "", model.Usage},
		"a file for standard input": {nil, []string{"SELECT 1", "--files-from", "list.txt"}, "", model.Usage},
		"a refused statement":       {fmt.Errorf("run: %w", &coreapi.QueryRefused{Msg: "no"}), []string{"SELECT 1"}, "project", model.Refused},
		"rules that are not ready":  {fmt.Errorf("%w: a bundle", coreapi.ErrNotReady), []string{"SELECT 1"}, "project", model.NotReady},
		"no rulebook":               {coreapi.ErrNoBook, []string{"SELECT 1"}, "project", model.NotReady},
		"a disk that fails":         {errors.New("read"), []string{"SELECT 1"}, "project", model.Failed},
	} {
		s := &session{pinned: true, err: c.err}
		exec(t, s, c.args...)
		if s.end.Word != c.want || s.of != c.of {
			t.Errorf("%s: ended %q on the %q, want %q on the %q", name, s.end.Word, s.of, c.want, c.of)
		}
	}
}

// TestTheLeadShowsEachCellAndEachPackageNotKnownInFull: a missing value is
// told from an empty text, a number is not cut, and a package whose rules are
// not known in full is named also when no row answers.
// Risk: an answer read as whole that is not.
func TestTheLeadShowsEachCellAndEachPackageNotKnownInFull(t *testing.T) {
	t.Parallel()
	missing := []model.MissingTag{{Package: "a/b", Dimension: "kind"}}
	got := lead(model.QueryAnswer{Rows: model.StoreRows{Columns: []string{"a", "b"}, Rows: [][]any{{nil, ""}, {0.1, int64(7)}, {math.Inf(1), true}}}, Missing: missing})
	want := []model.Block{
		model.Table{Columns: []model.Column{{Title: "a", Priority: 2}, {Title: "b", Priority: 1}}, Rows: [][]string{{"null", ""}, {"0.1", "7"}, {"+Inf", "true"}}},
		model.Note{Text: "the package a/b declares no tag of kind, so which rules apply to it is not known in full"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lead = %#v, want %#v", got, want)
	}
	if got := lead(model.QueryAnswer{Missing: missing}); len(got) != 2 || !reflect.DeepEqual(got[0], model.Note{Text: "no row answers the query"}) {
		t.Errorf("no row: lead = %#v, want its note and the package's", got)
	}
}
