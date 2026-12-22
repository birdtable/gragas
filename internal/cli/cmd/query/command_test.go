package query

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// session keeps the query it was handed and how the run ended.
type session struct {
	kit.Session  // every other method is the run's, which these tests never reach
	book, pinned bool
	stdin        []string
	answer       model.QueryAnswer
	err          error
	mute         bool // the run cannot say how it ended
	asked        model.QueryAsk
	of           string
	end          kit.Ending
	code         int
}

func (s *session) HoldsRulebook(context.Context) (bool, error) { return s.book, nil }
func (s *session) HoldsPin(context.Context) (bool, error)      { return s.pinned, nil }

func (s *session) Query(_ context.Context, q model.QueryAsk) (model.QueryAnswer, error) {
	s.asked, s.of = q, "rulebook"
	return s.answer, s.err
}

func (s *session) QueryProject(_ context.Context, q model.QueryAsk) (model.QueryAnswer, error) {
	s.asked, s.of = q, "project"
	return s.answer, s.err
}

func (s *session) QueryPaths(context.Context) ([]string, error) { return s.stdin, nil }
func (s *session) JSON() bool                                   { return false }
func (s *session) Exit(code int) error                          { s.code = code; return nil }

func (s *session) End(e kit.Ending) int {
	s.end = e
	if s.mute {
		return exit.Failed
	}
	code, _ := exit.Code(e.Word)
	return code
}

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

// TestAHookIsStoppedByABrokenLineAloneAndIsToldTheSame: with --hook a query
// that could be read exits 0 when it is answered, when a package declares no
// tag, and when no rules are there yet; every other end keeps its own code, and
// each end is said as it is without the flag. The table has a row that ends on
// each word of query's own and of a run's faults, so a new word needs a row.
// Risk: a hook that stops the work for a question nobody could answer, or one
// that is silent about a line that never works.
func TestAHookIsStoppedByABrokenLineAloneAndIsToldTheSame(t *testing.T) {
	t.Parallel()
	const sql = "SELECT 1"
	undeclared := []model.Undeclared{{Dimension: "kind", Warns: true, Packages: []string{"b"}}}
	words := map[model.Word]bool{}
	for name, c := range map[string]struct {
		s      session
		args   []string
		word   model.Word
		hooked int
	}{
		"an answer":                              {session{}, nil, model.Done, 0},
		"rules it could not decide":              {session{answer: model.QueryAnswer{Undeclared: undeclared, Undecided: 3}}, nil, model.Done, 0},
		"a package that declares no tag":         {session{answer: model.QueryAnswer{Refused: "b declares no kind"}}, nil, model.Refused, 0},
		"no rulebook":                            {session{err: coreapi.ErrNoBook}, nil, model.NotReady, 0},
		"two rulebooks":                          {session{err: coreapi.ErrTwoBooks}, nil, model.NotReady, exit.NotReady},
		"not ready, and no cause is known":       {session{err: coreapi.ErrNotReady}, nil, model.NotReady, exit.NotReady},
		"a run that writes the rulebook":         {session{err: &coreapi.OpenRecordError{Busy: "a run writes"}}, nil, model.Busy, exit.Busy},
		"a run that never closed":                {session{err: &coreapi.OpenRecordError{Run: "r"}}, nil, model.NotReady, exit.NotReady},
		"a query not in the tables' language":    {session{err: &coreapi.QueryRefused{Msg: "no"}}, nil, model.Refused, exit.Refused},
		"a param typed wrong":                    {session{}, []string{"--param", "=1"}, model.Usage, exit.Usage},
		"a disk that fails":                      {session{err: errors.New("read")}, nil, model.Failed, exit.Failed},
		"a refusal that could not be said":       {session{mute: true, answer: model.QueryAnswer{Refused: "b declares no kind"}}, nil, model.Refused, exit.Failed},
		"a not-ready end that could not be said": {session{mute: true, err: coreapi.ErrNoBook}, nil, model.NotReady, exit.Failed},
	} {
		plain, hook := c.s, c.s
		plain.pinned, hook.pinned = true, true
		exec(t, &plain, append([]string{sql}, c.args...)...)
		exec(t, &hook, append([]string{sql, "--hook"}, c.args...)...)
		words[c.word] = true
		own, _ := exit.Code(c.word)
		if c.s.mute {
			own = exit.Failed
		}
		if plain.end.Word != c.word || plain.code != own || hook.code != c.hooked {
			t.Errorf("%s: ended %q with %d, and %d in a hook, want %q with %d, and %d", name, plain.end.Word, plain.code, hook.code, c.word, own, c.hooked)
		}
		if !reflect.DeepEqual(hook.end, plain.end) {
			t.Errorf("%s: a hook is told %+v, want what a person is, %+v", name, hook.end, plain.end)
		}
	}
	for _, w := range append(slices.Clone(Row().Exits), model.Usage, model.Busy, model.Failed) {
		if !words[w] {
			t.Errorf("no row ends %q, so what a hook does with it is not decided", w)
		}
	}
}

// TestTheLeadShowsEachCellAndEachPackageNotKnownInFull: a missing value is
// told from an empty text, a number is not cut, and what the packages leave open
// is said also when no row answers.
// Risk: an answer read as whole that is not.
func TestTheLeadShowsEachCellAndEachPackageNotKnownInFull(t *testing.T) {
	t.Parallel()
	missing := []model.Undeclared{{Dimension: "kind", Warns: true, Tags: []string{"kind:cli"}, Packages: []string{"a/b"}, DeclaredIn: "pin.json"}}
	got := lead(model.QueryAnswer{Rows: model.StoreRows{Columns: []string{"a", "b"}, Rows: [][]any{{nil, ""}, {0.1, int64(7)}, {math.Inf(1), true}}}, Undeclared: missing, Undecided: 2})
	want := []model.Block{
		model.Table{Columns: []model.Column{{Title: "a", Priority: 2}, {Title: "b", Priority: 1}}, Rows: [][]string{{"null", ""}, {"0.1", "7"}, {"+Inf", "true"}}},
		model.Note{Text: "2 rules could not be decided: the package a/b declares no kind (kind:cli): add one to tags in pin.json, which a package's own manifest narrows"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lead = %#v, want %#v", got, want)
	}
	if got := lead(model.QueryAnswer{Undeclared: missing, Undecided: 2}); len(got) != 2 || !reflect.DeepEqual(got[0], model.Note{Text: "no row answers the query"}) {
		t.Errorf("no row: lead = %#v, want its note and the package's", got)
	}
}
