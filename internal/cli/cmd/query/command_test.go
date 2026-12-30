package query

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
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
	quiet        bool
	lined        []string
	screen       []string
	asJSON       bool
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
func (s *session) JSON() bool                                   { return s.asJSON }
func (s *session) Say(line string)                              { s.screen = append(s.screen, line) }
func (s *session) Document(any)                                 {}
func (s *session) Quiet()                                       { s.quiet = true }
func (s *session) Exit(code int) error                          { s.code = code; return nil }

func (s *session) End(e kit.Ending) int {
	s.end = e
	if s.mute {
		return exit.Failed
	}
	code, _ := exit.Code(e.Word)
	return code
}

func (s *session) Line(argv []string) (string, error) {
	s.lined = argv
	return "", errors.New("no line")
}

func (s *session) TryRulebook(string) {}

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
	return &session{book: true, err: &model.QueryRefused{Msg: "not run"}}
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
		"the settings of this call": {[]string{"SELECT 1", "--size-guard", "9", "--copy-threshold", "7"}, nil,
			model.QueryAsk{SQL: "SELECT 1", Flags: map[string]int{model.SettingSizeGuard: 9, model.SettingCopyThreshold: 7}}},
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
		"a size guard of nothing":   {nil, []string{"SELECT 1", "--size-guard", "0"}, "", model.Usage},
		"a copy from no rows":       {nil, []string{"SELECT 1", "--copy-threshold", "0"}, "", model.Usage},
		"a file for standard input": {nil, []string{"SELECT 1", "--files-from", "list.txt"}, "", model.Usage},
		"a refused statement":       {fmt.Errorf("run: %w", &model.QueryRefused{Msg: "no"}), []string{"SELECT 1"}, "project", model.Refused},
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

// TestAHookEndsZeroOnEveryEndAndIsToldTheSame: with --hook every end is 0, a
// wrong call included, each end is said as it is without the flag, and one
// that answers nothing and only a fault explains is said off standard output. The table has a row that ends on
// each word of query's own and of a run's faults, so a new word needs a row.
// Risk: a hook that stops a commit or refuses an edit, or one that is silent
// about a line that never works.
func TestAHookEndsZeroOnEveryEndAndIsToldTheSame(t *testing.T) {
	t.Parallel()
	const sql = "SELECT 1"
	undeclared := []model.Undeclared{{Dimension: "kind", Warns: true}}
	words := map[model.Word]bool{}
	for name, c := range map[string]struct {
		s     session
		args  []string
		word  model.Word
		quiet bool
	}{
		"an answer":                              {session{}, nil, model.Done, false},
		"rules it could not decide":              {session{answer: model.QueryAnswer{Undeclared: undeclared, Undecided: 3}}, nil, model.Done, false},
		"a tag that is not declared":             {session{answer: model.QueryAnswer{Refused: "no kind is declared"}}, nil, model.Refused, false},
		"no rulebook":                            {session{err: coreapi.ErrNoBook}, nil, model.NotReady, false},
		"two rulebooks":                          {session{err: coreapi.ErrTwoBooks}, nil, model.NotReady, true},
		"not ready, and no cause is known":       {session{err: coreapi.ErrNotReady}, nil, model.NotReady, true},
		"a run that writes the rulebook":         {session{err: &coreapi.OpenRecordError{Busy: "a run writes"}}, nil, model.Busy, true},
		"a run that never closed":                {session{err: &coreapi.OpenRecordError{Run: "r"}}, nil, model.NotReady, true},
		"a query not in the tables' language":    {session{err: &model.QueryRefused{Msg: "no"}}, nil, model.Refused, true},
		"a param typed wrong":                    {session{}, []string{"--param", "=1"}, model.Usage, true},
		"a disk that fails":                      {session{err: errors.New("read")}, nil, model.Failed, true},
		"a refusal that could not be said":       {session{mute: true, answer: model.QueryAnswer{Refused: "no kind is declared"}}, nil, model.Refused, false},
		"a not-ready end that could not be said": {session{mute: true, err: coreapi.ErrNoBook}, nil, model.NotReady, false},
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
		if plain.end.Word != c.word || plain.code != own || hook.code != 0 || hook.quiet != c.quiet {
			t.Errorf("%s: ended %q with %d, and %d in a hook quiet %v, want %q with %d, and 0 quiet %v", name, plain.end.Word, plain.code, hook.code, hook.quiet, c.word, own, c.quiet)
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

// TestTheLeadShowsEachCellAndWhatIsNotDecidedInFull: a missing value is told
// from an empty text, a number is not cut, and the rules that could not be
// decided are said also when no row answers.
// Risk: an answer read as whole that is not.
func TestTheLeadShowsEachCellAndWhatIsNotDecidedInFull(t *testing.T) {
	t.Parallel()
	missing := []model.Undeclared{{Dimension: "kind", Warns: true, Tags: []string{"kind:cli"}, DeclaredIn: "pin.json"}}
	got := lead(model.QueryAnswer{Rows: model.StoreRows{Columns: []string{"a", "b"}, Rows: [][]any{{nil, ""}, {0.1, int64(7)}, {math.Inf(1), true}}}, Undeclared: missing, Undecided: 2})
	want := []model.Block{
		model.Table{Columns: []model.Column{{Title: "a", Priority: 2}, {Title: "b", Priority: 1}}, Rows: [][]string{{"null", ""}, {"0.1", "7"}, {"+Inf", "true"}}},
		model.Note{Text: "2 rules could not be decided: this project declares no kind (kind:cli): add one to tags in pin.json"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lead = %#v, want %#v", got, want)
	}
	if got := lead(model.QueryAnswer{Undeclared: missing, Undecided: 2}); len(got) != 2 || !reflect.DeepEqual(got[0], model.Note{Text: "no row answers the query"}) {
		t.Errorf("no row: lead = %#v, want its note and the rules not decided", got)
	}
}

// TestAQueryRefusesAnEmptyRulebookFolder: --try-rulebook given an empty path is
// a usage error, never a query of the pinned release.
//
// Risk: an unset variable, and the release read without a word. Planted: the
// empty path taken as no flag.
func TestAQueryRefusesAnEmptyRulebookFolder(t *testing.T) {
	t.Parallel()
	s := &session{pinned: true}
	exec(t, s, "select 1", "--try-rulebook", "")
	if s.end.Word != model.Usage || !strings.Contains(s.end.What, kit.RulebookEmpty) || s.of != "" {
		t.Errorf("ended %+v, asked of %q, want the usage error and no query", s.end, s.of)
	}
}

// TestAQuerySaysWhatItReadOfTheRelease: over a rulebook folder the answer says
// the locked release's copy was read, which query does for the project's facts.
//
// Risk: the listing says the lock's digests were not looked at, and they were.
func TestAQuerySaysWhatItReadOfTheRelease(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		release string
		held    bool
	}{"a pin of a release": {"1.1.0", true}, "a pin of a folder": {}} {
		var said []string
		for _, b := range lead(model.QueryAnswer{LockedRead: c.release, Unreleased: &model.UnreleasedRulebook{Folder: "book"}}) {
			if n, ok := b.(model.Note); ok {
				said = append(said, n.Text)
			}
		}
		all := strings.Join(said, "\n")
		if strings.Contains(all, "was read and held to the lock") != c.held || strings.Contains(all, "digests") {
			t.Errorf("%s: the lead says:\n%s", name, all)
		}
	}
}

// TestATriedQuerysNextRowsAreOfTheSameFolder: the command a cut answer gives
// names the tried folder, of a SELECT as text and under --json, and of --file.
// Risk: the next rows are the pinned release's, taken for the folder's.
func TestATriedQuerysNextRowsAreOfTheSameFolder(t *testing.T) {
	t.Parallel()
	cut := model.QueryAnswer{Rows: model.StoreRows{Columns: []string{"a"}, Rows: [][]any{{"x"}}}, Cut: &model.QueryCut{Total: 3, Tokens: 9, Limit: 1}}
	for name, asJSON := range map[string]bool{"text": false, "json": true} {
		s := &session{pinned: true, answer: cut, asJSON: asJSON}
		exec(t, s, "SELECT a", "--try-rulebook", "book")
		if got := strings.Join(s.lined, " "); !strings.Contains(got, "--try-rulebook book --offset 1") {
			t.Errorf("%s: the next rows are asked by %q, want the folder", name, got)
		}
	}
	s := &session{pinned: true, answer: cut}
	exec(t, s, "--file", "a.go", "--try-rulebook", "book")
	if s.asked.Next == nil {
		t.Fatal("no next command for the rules of a file")
	}
	s.asked.Next(2)
	if got := strings.Join(s.lined, " "); !strings.Contains(got, "--try-rulebook book --offset 2") {
		t.Errorf("--file: the next rows are asked by %q, want the folder", got)
	}
}

// TestATriedQueryStartsWithItsTwoLinesAndSaysThemOnce: before the rows of a
// SELECT and before the rules of --file.
// Risk: the folder that was read is said after what was read of it, or twice.
func TestATriedQueryStartsWithItsTwoLinesAndSaysThemOnce(t *testing.T) {
	t.Parallel()
	said := &model.UnreleasedRulebook{Folder: "book", Project: "p"}
	first := kit.TriedQuery(said, "")
	got := lead(model.QueryAnswer{Unreleased: said, Rows: model.StoreRows{Columns: []string{"a"}, Rows: [][]any{{"x"}}}})
	if len(got) != 3 || !reflect.DeepEqual(got[:2], first) {
		t.Errorf("a SELECT's lead = %#v, want the two lines, then the rows", got)
	}
	s := &session{pinned: true, answer: model.QueryAnswer{Unreleased: said, Rules: &model.QueryRules{Rows: 1, Groups: 1, Text: []byte("the rules\n")}}}
	exec(t, s, "--file", "a.go", "--try-rulebook", "book")
	want := []string{first[0].(model.Note).Text, first[1].(model.Note).Text, "", "the rules"}
	if !reflect.DeepEqual(s.screen, want) || len(s.end.Lead) != 0 {
		t.Errorf("--file said %q and led %#v, want the two lines, the rules, and no line again", s.screen, s.end.Lead)
	}
}
