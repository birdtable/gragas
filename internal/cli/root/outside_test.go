package root

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/shell"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARunIsSaidAgainAsOneQuotedLineOrInWords: each ending that tells a person
// to run the same command again prints it quoted whole for the run's shell, an
// argument with a space, a semicolon and a quote as one word, and says it in
// words where no line can carry an argument, one with a newline among them.
// Risk: a pasted line that runs a part of an argument as a command of its own.
func TestARunIsSaidAgainAsOneQuotedLineOrInWords(t *testing.T) {
	t.Parallel()
	const plain, broken = "a b;'c", "a b;'c\nd"
	refused := func(err error) func(p *Process) {
		return func(p *Process) { p.World.Lock = refusingRunLock{err: fmt.Errorf("no: %w", err)} }
	}
	// clear is the next of a cache clear that set stops.
	clearing := func(ctx context.Context, set func(p *Process)) func(*testing.T, shell.Dialect, string) string {
		return func(t *testing.T, d shell.Dialect, arg string) string {
			t.Helper()
			_, _, out := cacheRun(ctx, t, world(t), func(p *Process) { p.Dialect = d; set(p) }, "--config", arg, "--apply", "--json")
			return answered(t, out.String()).Next
		}
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	for _, e := range []struct {
		name, lead, before, after string
		next                      func(t *testing.T, d shell.Dialect, arg string) string
	}{
		{"a held run lock", "let it finish, then run this again: ", "gragas cache clear --config ", " --apply --json", clearing(t.Context(), refused(port.ErrHeld))},
		{"a carried state folder", carriedFix, "gragas cache clear --config ", " --apply --json", clearing(t.Context(), refused(port.ErrCarried))},
		{"another account's lock", "run this again as the account that owns that folder: ", "gragas cache clear --config ", " --apply --json", clearing(t.Context(), refused(port.ErrNotOwner))},
		{"a stop before the run lock", "", "gragas cache clear --config ", " --apply --json", clearing(stopped, refused(context.Canceled))},
		{"a carried state folder, listed", carriedFix, "gragas cache list --config ", " --json", func(t *testing.T, d shell.Dialect, arg string) string {
			t.Helper()
			p, out := process(t, world(t), "cache", "list", "--config", arg, "--json")
			p.Dialect = d
			p.Config = config.Config{StateDir: fakeState(), CacheDir: fakeCache(), Settings: config.Defaults()}
			p, sc := attach(t, p)
			sc.out.Seed(fakeState(), map[string]string{})
			sc.out.Seed(fakeCache(), map[string]string{})
			p.World.FileJournal = carriedJournal{p.World.FileJournal}
			Execute(t.Context(), p)
			return answered(t, out.String()).Next
		}},
		{"a prove beside a writer", "let it finish, then run this again: ", "gragas prove ", " --apply", func(_ *testing.T, d shell.Dialect, arg string) string {
			s := &session{json: true, applied: true, p: Process{Dialect: d}}
			s.proveEnded(nil, model.ProveRequest{Only: []string{arg}, Level: model.Isolated}, coreapi.Proved{Word: model.Busy, Why: "held"})
			return s.ended.next
		}},
	} {
		for d, word := range map[shell.Dialect]string{shell.POSIX: `'a b;'\''c'`, shell.PowerShell: `'a b;''c'`} {
			t.Run(e.name+", "+d.String(), func(t *testing.T) {
				t.Parallel()
				if got, want := e.next(t, d, plain), e.lead+e.before+word+e.after; got != want {
					t.Errorf("next = %q, want %q", got, want)
				}
				got := e.next(t, d, broken)
				if !strings.HasPrefix(got, e.lead+"the same command") || strings.ContainsAny(got, "\n") || strings.Contains(got, "gragas cache") || !strings.Contains(got, `"a b;'c\nd"`) {
					t.Errorf("next = %q, want %q, then words that name the argument, and no line", got, e.lead)
				}
			})
		}
	}
}

// TestAnOutsideValueStartsNoLineOfARunsWarnings: a warning that holds an
// outside value with a newline in it is handed to the terminal as one line. Risk: a file's name that
// writes a line of its own on standard error, read as gragas's.
func TestAnOutsideValueStartsNoLineOfARunsWarnings(t *testing.T) {
	t.Parallel()
	_, sc, _ := cacheRun(t.Context(), t, world(t), func(p *Process) {
		p.World.Lock = &refusingLock{wait: errors.New("open a\nerror: b: no such file")}
	}, "--apply")
	if !slices.ContainsFunc(sc.diag.Said, func(l string) bool {
		return strings.Contains(l, "open a") && strings.HasSuffix(l, "error: b: no such file")
	}) {
		t.Errorf("standard error was said %q, want the value whole in one line", sc.diag.Said)
	}
}

// TestOnlyErrorsOurCodeJoinedAreALineEach: errors joined by errors.Join are a
// line each, and a newline in any one error's own text ends no line, a join's
// under a wrap among them. Risk: an outside value that writes a line of its own on standard
// error, or a list of faults run together in one line.
func TestOnlyErrorsOurCodeJoinedAreALineEach(t *testing.T) {
	t.Parallel()
	outside, two := errors.New("open a\nerror: b"), errors.New("two")
	for _, c := range []struct {
		name string
		say  func(s *session)
		want []string
	}{
		{"a warning", func(s *session) { s.warn("not released: %v", outside) }, []string{"warning: not released: open a\nerror: b"}},
		{"a failure", func(s *session) { s.die("not read: %v", outside) }, []string{"error: not read: open a\nerror: b"}},
		{"a cause", func(s *session) { planHost{s}.Fault(outside) }, []string{"error: open a\nerror: b"}},
		{"a newline before the wrapped error", func(s *session) { planHost{s}.Fault(fmt.Errorf("read %s: %w", "a\nb", two)) }, []string{"error: read a\nb: two"}},
		{"joined", func(s *session) { s.warn("not released: %v", errors.Join(outside, two)) }, []string{"warning: not released: open a\nerror: b", "         two"}},
		{"joined under a wrap", func(s *session) {
			planHost{s}.Fault(fmt.Errorf("put back: %w", fmt.Errorf("write: %w", errors.Join(two, outside))))
		}, []string{"error: put back: write: two\nopen a\nerror: b"}},
		{"joined in a join", func(s *session) { planHost{s}.Fault(errors.Join(errors.Join(two, outside), two)) }, []string{"error: two", "       open a\nerror: b", "       two"}},
		{"two wrapped in a sentence", func(s *session) { planHost{s}.Fault(fmt.Errorf("%w, and %w", two, outside)) }, []string{"error: two, and open a\nerror: b"}},
		{"our own lines", func(s *session) { s.dieSaying("", "no command given", "see `gragas --help`") }, []string{"error: no command given", "       see `gragas --help`"}},
	} {
		term := &saidLines{}
		c.say(&session{p: Process{Diagnostics: term}})
		if !slices.Equal(term.said, c.want) {
			t.Errorf("%s: said %q, want %q", c.name, term.said, c.want)
		}
	}
}
