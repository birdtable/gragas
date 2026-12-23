package root

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// typedLogin is an address with a login, and typedPassword the part of it no
// answer, plan or file may hold.
const (
	typedPassword = "kumquat"
	typedLogin    = "https://someone:" + typedPassword + "@host.example/r"
	// bareLogin is a login with no scheme, in a sentence
	bareLogin = "see someone:" + typedPassword + "@host.example today"
)

// changing are the commands that plan a change from words typed, each with its
// arguments.
func changing() map[string][]string {
	return map[string][]string{
		"waive": {"go.style.1"}, "baseline": {"old"}, "withdraw": {"1.0.0"}, "upgrade": nil, "preset": nil, "release": nil,
		"rule new": nil, "rule edit": {"go.style.1"}, "rule promote": {"go.style.1"}, "rule demote": {"go.style.1"}, "rule retire": {"go.style.1"},
		"plugin add": {"bundle"}, "plugin upgrade": {"bundle", "demo"}, "plugin record": {"bundle"},
	}
}

// needed are the flags a command asks for before it plans.
func needed() map[string][]string {
	return map[string][]string{
		"rule new":    {"--concern", "go.style", "--statement", "Name returns.", "--strength", "should"},
		"rule demote": {"--reason", "It is not ready."},
		"rule retire": {"--reason", "It is not ready."},
	}
}

// TestAPlanTakesNoAddressTyped: an address with a login, typed as any argument
// or any flag of a command that plans a change, ends the run as a usage error
// before a plan is made, and is in no answer, no run record and no file.
// Planted failure: the words of a change not judged before its plan.
func TestAPlanTakesNoAddressTyped(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}}).newRoot(t.Context())
	for name, args := range changing() {
		words := strings.Fields(name)
		c, rest, err := tree.Find(words)
		if err != nil || len(rest) > 0 {
			t.Fatalf("%s is no command: %v", name, err)
		}
		var runs [][]string
		for _, login := range []string{typedLogin, bareLogin} {
			for i := range args {
				typed := slices.Clone(args)
				typed[i] = login
				runs = append(runs, slices.Concat(words, typed, needed()[name]))
			}
			for _, flag := range stringFlags(c) {
				runs = append(runs, slices.Concat(words, args, needed()[name], []string{flag, login}))
			}
		}
		for _, run := range runs {
			for _, given := range [][]string{nil, {"--apply"}, {"--apply", "--json"}} {
				t.Run(strings.Join(slices.Concat(run, given), " "), func(t *testing.T) {
					t.Parallel()
					j := newJournal(t, nil, slices.Concat(run, given)...)
					var log porttest.Fake
					var out strings.Builder
					j.p.Runs, j.p.Stdout = log.RunLog(), &out
					j.p.History = func(string) (port.History, error) {
						t.Error("the run went on to its plan")
						return j.p.World.History, nil
					}
					code := j.run()
					all := j.told() + sayOf(j) + out.String()
					for _, r := range log.Runs {
						all += fmt.Sprintf("%+v", *r)
					}
					if code != exit.Usage || !strings.Contains(all, "so it is not shown") || !strings.Contains(all, "gragas help "+name) {
						t.Errorf("exit %d, want a usage error that says an address is not shown:\n%s", code, all)
					}
					if strings.Contains(all, typedPassword) || len(j.runs()) > 0 {
						t.Errorf("the run says or keeps the address:\n%s", all)
					}
				})
			}
		}
	}
}

// stringFlags are the flags of c itself that take words, as typed.
func stringFlags(c *cobra.Command) []string {
	var out []string
	c.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if strings.HasPrefix(f.Value.Type(), "string") && c.InheritedFlags().Lookup(f.Name) == nil {
			out = append(out, "--"+f.Name)
		}
	})
	return out
}

// TestAnAnswerAtATerminalIsJudgedAsItsFlag: an address with a login, typed as
// the answer to a question, ends the run as its flag would, with no plan and
// nothing repeated. Planted failure: the flags judged before the questions.
func TestAnAnswerAtATerminalIsJudgedAsItsFlag(t *testing.T) {
	t.Parallel()
	for flag, args := range map[string][]string{"--reason": {"demote", "go.style.1"}, "--statement": {"new", "--concern", "go.style", "--strength", "should"}} {
		login := typedLogin
		if flag == "--reason" {
			login = bareLogin
		}
		j := ruleStoreRun(t, append(args, "--apply")...)
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{login}})
		code := j.run()
		all := j.told() + sayOf(j)
		if code != exit.Usage || len(j.sc.out.Asked) != 1 || !strings.Contains(all, flag+" is given ") {
			t.Errorf("%s: exit %d after %d questions, want a usage error that names it:\n%s", flag, code, len(j.sc.out.Asked), all)
		}
		if strings.Contains(all, typedPassword) || j.file("history.jsonl") != "" || j.file("rules.jsonl") != storedRule {
			t.Errorf("%s: the run says or keeps the answer:\n%s", flag, all)
		}
	}
}

// TestAChangeTakesALink: a link with a query or a fragment is written as typed
// where a person gives a reason, an owner, a ticket or a statement. Planted
// failure: every flag judged by the rule for a release's address.
func TestAChangeTakesALink(t *testing.T) {
	t.Parallel()
	for _, link := range []string{"https://host.example/x?id=3", "https://host.example/x#c4"} {
		t.Run("a statement, "+link, func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, "edit", "go.style.1", "--statement", link, "--apply")
			if code := j.run(); code != exit.Done || !strings.Contains(j.file("rules.jsonl"), link) {
				t.Errorf("exit %d, want the statement written:\n%s", code, j.told()+sayOf(j))
			}
		})
		t.Run("a waiver, "+link, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("init ends %d\n%s", code, j.told())
			}
			j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
			j.p.Args = []string{"waive", "std.errors.2", "--path", "internal/legacy", "--reason", link, "--waiver-kind", "legacy",
				"--waiver-owner", link, "--expiry", "2027-12-31", "--ticket", link, "--apply"}
			if code := j.run(); code != exit.Done || strings.Count(j.file(".gragas/waivers.json"), link) != 3 {
				t.Errorf("exit %d, want the waiver written with its three links:\n%s\n%s", code, j.told()+sayOf(j), j.file(".gragas/waivers.json"))
			}
		})
	}
}

// TestALineCarriesNoAddressTyped: a line to paste is not made of words that
// hold an address with a login, in any shell, and the error that says so, like
// the one for a character no line carries, repeats nothing of it. A link's
// query stays in the line. Planted failure: the words of a line not judged.
func TestALineCarriesNoAddressTyped(t *testing.T) {
	t.Parallel()
	s := &session{rec: &recorder{}}
	for _, words := range [][]string{
		{"query", "SELECT 1", "--param", "name=" + typedLogin}, {"release", "--releases", typedLogin}, {"prove", typedLogin}, {"plugin", "test", typedLogin, "--json"},
	} {
		line, err := s.line(append([]string{"gragas"}, words...))
		if line != "" || err == nil || strings.Contains(err.Error(), typedPassword) {
			t.Errorf("%q: line %q, %v, want an error that repeats nothing typed", words, line, err)
		}
	}
	if line, err := s.line([]string{"gragas", "query", "SELECT 1", "--param", "at=https://host.example/x?id=3"}); err != nil || !strings.Contains(line, "x?id=3") {
		t.Errorf("a link with a query: %q, %v, want its line", line, err)
	}
	if _, err := recordLine([]string{"gragas", "waive", typedLogin + "\t"}); err == nil || strings.Contains(err.Error(), typedPassword) {
		t.Errorf("a word with a tab: %v, want an error that repeats nothing typed", err)
	}
}

// TestAUsageErrorRepeatsNoAddress: a command line that is not understood is
// answered with no part of an address with a login typed in it, wherever it
// stands, and any other keeps its own words, beside a link too. Planted
// failure: the flag parser's own text printed.
func TestAUsageErrorRepeatsNoAddress(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{typedLogin}, {"--" + typedLogin}, {"check", "--" + typedLogin}, {"check", "-" + typedLogin}, {"check", "--" + typedLogin + "?a=b"},
		{"baseline", "old", "--count", typedLogin}, {"baseline", "old", "--count=" + typedLogin}, {"rule", typedLogin}, {"check", "--jsn", typedLogin},
	} {
		for _, form := range [][]string{nil, {"--json"}} {
			j := newJournal(t, nil, slices.Concat(args, form)...)
			var out strings.Builder
			j.p.Stdout = &out
			code := j.run()
			all := j.told() + sayOf(j) + out.String()
			if code != exit.Usage || !strings.Contains(all, "so it is not shown") || !strings.Contains(all, "--help") || strings.Contains(all, typedPassword) {
				t.Errorf("%q: exit %d, want a usage error that repeats nothing of the address:\n%s", slices.Concat(args, form), code, all)
			}
		}
	}
	j := newJournal(t, nil, "waive", "go.style.1", "--ticket", "https://host.example/x?id=3", "--reasn", "x")
	if code := j.run(); code != exit.Usage || !strings.Contains(j.told()+sayOf(j), "unknown flag: --reasn") || !strings.Contains(j.told()+sayOf(j), "--reason") {
		t.Errorf("exit %d, want the flag not known and the one nearest:\n%s", code, j.told()+sayOf(j))
	}
}

// TestAnAnswerHidesTheAddressTyped: a command that only reads, given an
// address with a login where it takes a name, a path or a kind, says in its
// text and its document that it is not shown, and any other word as typed.
// query says a sentence of its own for such a word, which quotes nothing, and
// never repeats what --files-from was given.
// Planted failure: the word printed as it came.
func TestAnAnswerHidesTheAddressTyped(t *testing.T) {
	t.Parallel()
	// what query says instead of "(not shown"
	quotesNothing := map[string]string{
		"a param, no equals":     "a word given has no equals sign",
		"a param, not a name":    "a word given is not a name",
		"a param, an early sign": "a word given is not a name",
		"a path":                 "a path given holds an address",
		"the paths' source":      "--files-from takes - alone",
	}
	for name, args := range map[string][]string{
		"a table":                {"schema", "%"},
		"a param, no equals":     {"query", "SELECT 1", "--param", "%"},
		"a param, not a name":    {"query", "SELECT 1", "--param", "%/?a=b"},
		"a param, an early sign": {"query", "SELECT 1", "--param", "https://a=b:" + typedPassword + "@host.example"},
		"a path":                 {"query", "SELECT 1", "--file", "%/../../../../../x"},
		"the paths' source":      {"query", "SELECT 1", "--files-from", "%"},
		"a level":                {"prove", "--level", "%"},
		"a kind of document":     {"contract", "validate", "go.mod", "--as", "%"},
	} {
		for _, form := range [][]string{nil, {"--json"}} {
			for typed, want := range map[string]string{typedLogin: "(not shown", "no-such": "no-such"} {
				if typed != typedLogin && strings.HasPrefix(name, "a param, an") {
					continue // the row holds its own address
				}
				if said, ok := quotesNothing[name]; ok && (typed == typedLogin || name == "the paths' source") {
					want = said
				}
				run := slices.Concat(args, form)
				for i := range run {
					run[i] = strings.ReplaceAll(run[i], "%", typed)
				}
				j := newJournal(t, map[string]string{"go.mod": "module x\n"}, run...)
				var out strings.Builder
				j.p.Stdout = &out
				// a query reads the history, and there is none here
				j.p.History = func(string) (port.History, error) { return nil, errors.New("no git here") }
				code := j.run()
				all := j.told() + sayOf(j) + out.String()
				if code == exit.Done || !strings.Contains(all, want) || strings.Contains(all, typedPassword) {
					t.Errorf("%s, %q: exit %d, want it to say %s:\n%s", name, run, code, want, all)
				}
			}
		}
	}
}

// TestAUsageErrorRepeatsNoBareLogin: a command line that is not understood
// repeats no login written with no scheme. Planted failure: cobra's own text
// judged for an address with a scheme alone.
func TestAUsageErrorRepeatsNoBareLogin(t *testing.T) {
	t.Parallel()
	const login = "someone:" + typedPassword + "@host.example"
	const quoted = "someone:\"" + typedPassword + "/x@host.example"
	for _, args := range [][]string{{login}, {"--" + login}, {"check", "-" + login}, {"baseline", "old", "--count", login}, {quoted}, {"baseline", "old", "--count", quoted}} {
		j := newJournal(t, nil, args...)
		code := j.run()
		if all := j.told() + sayOf(j); code != exit.Usage || strings.Contains(all, typedPassword) {
			t.Errorf("%q: exit %d, want a usage error that repeats nothing of the login:\n%s", args, code, all)
		}
	}
}

// TestInitTakesNoLogin: a new rulebook keeps no login typed as its name or an
// owner, by flag or as the answer to a question. Planted failure: init's words
// judged for an address with a scheme alone.
func TestInitTakesNoLogin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ args, answers []string }{
		"an owner":        {args: []string{"--name", "demo", "--owner", bareLogin}},
		"a name":          {args: []string{"--name", bareLogin, "--owner", "team-a"}},
		"a name answered": {args: []string{"--owner", "team-a"}, answers: []string{bareLogin}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := initProcess(t, map[string]string{"a.txt": "x"}, slices.Concat([]string{"--kind", "rulebook", "--apply"}, c.args)...)
			var log porttest.Fake
			j.p.Runs = log.RunLog()
			j.sc.out.SeedTerminal(porttest.Term{Asking: c.answers != nil, Answers: c.answers})
			code := j.run()
			all := j.told() + sayOf(j)
			for _, r := range log.Runs {
				all += fmt.Sprintf("%+v", *r)
			}
			if code != exit.Usage || !strings.Contains(all, "not shown") || strings.Contains(all, typedPassword) || j.has("rulebook.yaml") {
				t.Errorf("exit %d, want a usage error that keeps nothing:\n%s", code, all)
			}
		})
	}
}
