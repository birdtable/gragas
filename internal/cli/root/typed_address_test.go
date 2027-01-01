package root

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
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

// typedLogins are words that hold an address with a login: alone, in the middle
// of a sentence, with a user alone, with a scheme in capitals, as the second
// address of two, and after a scheme that is not the web's.
func typedLogins() []string {
	return []string{
		typedLogin, "Old code, see " + typedLogin + " for it.", "see https://" + typedPassword + "@host.example/a.git",
		"see HTTPS://" + typedPassword + "@host.example/a.git", "https://host.example/a and https://" + typedPassword + "@host.example/b",
		"see ssh://someone:" + typedPassword + "@host.example/r",
	}
}

// writingOtherwise are the commands that write and are not in changing, each
// with its arguments: init, whose rows are its own, and those whose words go in
// no plan.
func writingOtherwise() map[string][]string {
	return map[string][]string{
		"init": nil, "bind": {"go.style.1", "lint", "x", "--rung", "1", "--run-point", "commit"}, "cache clear": nil, "check": nil, "contract fixture": {"finding"}, "docs": nil, "explorer": nil, "fetch": nil, "journal recover": nil,
		"plugin approve": {"bundle"}, "verify approve": nil, "prove": {"go.style.1"}, "release tag": {"out"}, "validate": nil,
	}
}

// TestEveryCommandThatWritesIsJudgedForALogin: each command of the tree that
// writes is among those the rows below give a login, in changing or in
// writingOtherwise and not in both.
//
// Risk: a new command takes a login into its plan and no row says so.
func TestEveryCommandThatWritesIsJudgedForALogin(t *testing.T) {
	t.Parallel()
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if _, may := c.Annotations[writes]; may {
			name := strings.Join(strings.Fields(c.CommandPath())[1:], " ")
			_, plans := changing()[name]
			_, other := writingOtherwise()[name]
			if plans == other {
				t.Errorf("%s writes: in changing %t, in writingOtherwise %t, want one of them", name, plans, other)
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk((&session{rec: &recorder{}}).newRoot(t.Context()))
}

// runsWith are the command lines that give login to c, in the place of each of
// its arguments and as each of its flags that take words, beside more.
func runsWith(c *cobra.Command, login string, args, more []string) [][]string {
	words := strings.Fields(c.CommandPath())[1:]
	var runs [][]string
	for i := range args {
		typed := slices.Clone(args)
		typed[i] = login
		runs = append(runs, slices.Concat(words, typed, more))
	}
	for _, flag := range stringFlags(c) {
		runs = append(runs, slices.Concat(words, args, more, []string{flag, login}))
	}
	return runs
}

// changing are the commands that plan a change from words typed, each with its
// arguments.
func changing() map[string][]string {
	return map[string][]string{
		"waive": {"go.style.1"}, "baseline": {"old"}, "withdraw": {"1.0.0"}, "archive": {"globex"}, "upgrade": nil, "raise": {"go.style.1"}, "leave": nil, "switch": {"globex", "2.0.0"}, "preset": nil, "release": nil, "release review": {"no-loops"},
		"rule new": nil, "rule edit": {"go.style.1"}, "rule promote": {"go.style.1"}, "rule demote": {"go.style.1"}, "rule retire": {"go.style.1"},
		"plugin add": {"bundle"}, "plugin upgrade": {"bundle", "demo"}, "plugin record": {"bundle"},
		"tags add": {"language:go"}, "tags remove": {"language:go"},
		"source new": nil, "decision new": nil, "decision govern": nil,
	}
}

// needed are the flags a command asks for before it plans.
func needed() map[string][]string {
	return map[string][]string{
		"release review":  {"--reviewer", "me"},
		"baseline":        {"--findings-owner", "me", "--ticket", "acme/app#1", "--zero-by", "v1"},
		"switch":          {"--from", "https://example.test/globex.git", "--content-hash", "t2:" + strings.Repeat("0", 64)},
		"rule new":        {"--concern", "go.style", "--statement", "Name returns.", "--strength", "should"},
		"rule demote":     {"--reason", "It is not ready."},
		"rule retire":     {"--reason", "It is not ready."},
		"source new":      {"--slug", "effective-go", "--source-kind", "guide", "--title", "Effective Go", "--locator", "https://go.dev/doc/effective_go"},
		"decision govern": {"--decision", "wrap", "--setting", "review_days", "--new-value", "180"},
		"decision new":    {"--slug", "wrap", "--title", "Wrap errors", "--text", "The cause is kept.", "--rejected", "return it bare: the step is lost"},
	}
}

// TestAPlanTakesNoAddressTyped: an address with a login, typed anywhere in any
// argument or any flag of a command that plans a change, ends the run as a usage error
// before a plan is made, and is in no answer, no run record and no file.
func TestAPlanTakesNoAddressTyped(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}}).newRoot(t.Context())
	for name, args := range changing() {
		c, rest, err := tree.Find(strings.Fields(name))
		if err != nil || len(rest) > 0 {
			t.Fatalf("%s is no command: %v", name, err)
		}
		var runs [][]string
		for _, login := range append(typedLogins(), bareLogin) {
			runs = append(runs, runsWith(c, login, args, needed()[name])...)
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

// cannotOpen is a tree that answers err for the folder typed, the folder in
// the error as a system writes it, and opens every other folder as the tree it
// wraps does.
type cannotOpen struct {
	port.Tree
	typed string
	err   error
}

func (c cannotOpen) Open(dir string) (model.Root, error) {
	if dir == c.typed {
		return "", &fs.PathError{Op: "open", Path: dir, Err: c.err}
	}
	return c.Tree.Open(dir)
}

// refusedOpen is one way a system refuses the folder typed to release tag,
// with what the run then ends on.
type refusedOpen struct {
	err   error
	code  int
	wants []string
}

// refusedOpens are the two ways: a folder that is not there is refused in
// words of its own, and any other fault is said by its cause alone, without
// the system's error, which holds the folder as typed.
func refusedOpens() map[string]refusedOpen {
	return map[string]refusedOpen{
		"not there":     {fs.ErrNotExist, exit.Refused, []string{"there is no folder (not shown: it ", " to tag"}},
		"not permitted": {fs.ErrPermission, exit.Failed, []string{"open the release folder: permission denied"}},
	}
}

// TestACommandWithNoPlanOfItsWordsSaysNoLogin: a command that writes and plans
// nothing of the words typed says and records no login given to it, and keeps
// none in a journal.
//
// Risk: a command left out of the rows above keeps a login.
func TestACommandWithNoPlanOfItsWordsSaysNoLogin(t *testing.T) {
	t.Parallel()
	tree := (&session{rec: &recorder{}}).newRoot(t.Context())
	for name, args := range writingOtherwise() {
		c, rest, err := tree.Find(strings.Fields(name))
		if err != nil || len(rest) > 0 {
			t.Fatalf("%s is no command: %v", name, err)
		}
		if name == "init" {
			continue // TestInitTakesNoLoginInAnyFlag
		}
		for _, login := range typedLogins() {
			for _, run := range runsWith(c, login, args, nil) {
				row := strings.Join(run, " ")
				if name != "release tag" {
					t.Run(row, func(t *testing.T) {
						t.Parallel()
						endsSayingNoLogin(t, name, run, login, refusedOpen{})
					})
					continue
				}
				for how, refused := range refusedOpens() {
					t.Run(row+", "+how, func(t *testing.T) {
						t.Parallel()
						endsSayingNoLogin(t, name, run, login, refused)
					})
				}
			}
		}
	}
}

// endsSayingNoLogin runs one row: the run ends on the login, says and keeps
// no password, and is cut short by no panic. A release tag row also ends as
// refused says. A failure names the command and the kind of output, never
// what the output holds.
func endsSayingNoLogin(t *testing.T, name string, run []string, login string, refused refusedOpen) {
	t.Helper()
	j := newJournal(t, nil, append([]string{"--json"}, run...)...)
	j.sc.out.SeedBundles(string(j.root), map[model.PluginRef]model.PluginBundle{})
	var log porttest.Fake
	var out strings.Builder
	j.p.Runs, j.p.Stdout = log.RunLog(), &out
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	if refused.err != nil {
		j.p.World.Tree = cannotOpen{Tree: j.p.World.Tree, typed: login, err: refused.err}
	}
	code := j.run()
	answered := j.told() + sayOf(j) + out.String()
	kept := ""
	for _, r := range log.Runs {
		kept += fmt.Sprintf("%+v", *r)
	}
	journal := ""
	for _, r := range j.runs() {
		journal += string(r.Extra)
	}
	for kind, text := range map[string]string{"answer": answered, "run record": kept, "journal": journal} {
		if strings.Contains(text, typedPassword) {
			t.Errorf("%s: the %s holds the password", name, kind)
		}
	}
	// The root recovers a panic and ends the run as failed, so without this a
	// run that fell over would pass for one that refused, before it said or
	// kept anything.
	if strings.Contains(answered+kept, "hit a bug and stopped") {
		t.Errorf("%s was cut short by a panic", name)
	}
	if code == exit.Done {
		t.Errorf("%s: exit %d, want a run that ends on the login", name, code)
	}
	if refused.err == nil {
		return
	}
	if code != refused.code {
		t.Errorf("%s: exit %d, want %d", name, code, refused.code)
	}
	for _, want := range refused.wants {
		if !strings.Contains(answered, want) {
			t.Errorf("%s: the answer does not hold %q", name, want)
		}
	}
}

// TestInitTakesNoLoginInAnyFlag: a login given to init, for a rulebook, for a project and
// for the harnesses of a project, ends the run before anything is written. As a
// flag that the form leaves out of its lines it is not judged, and there too no
// answer, no run record, no journal and no file holds it.
//
// Risk: the owner of a new rulebook, which is shared, holds a password.
func TestInitTakesNoLoginInAnyFlag(t *testing.T) {
	t.Parallel()
	c, _, err := (&session{rec: &recorder{}}).newRoot(t.Context()).Find([]string{"init"})
	if err != nil {
		t.Fatal(err)
	}
	leftOut := map[string][]string{"a rulebook": projectOnly(), "a project": rulebookOnly()}
	for form, more := range map[string][]string{
		"a rulebook":    {"--kind", "rulebook", "--name", "demo", "--owner", "team-a"},
		"a project":     {"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"},
		"its harnesses": {"--kind", "project"},
	} {
		for _, login := range typedLogins() {
			for _, run := range runsWith(c, login, nil, more) {
				for _, given := range [][]string{nil, {"--apply"}} {
					t.Run(form+"/"+strings.Join(slices.Concat(run, given), " "), func(t *testing.T) {
						t.Parallel()
						j, _ := releasedInit(t, nil, slices.Concat(run[1:], given)...)
						var log porttest.Fake
						j.p.Runs = log.RunLog()
						before := len(j.sc.out.Writes)
						code := j.run()
						all := j.told() + sayOf(j)
						for _, r := range log.Runs {
							all += fmt.Sprintf("%+v", *r)
						}
						for _, r := range j.runs() {
							all += string(r.Extra)
						}
						for _, w := range j.sc.out.Writes[before:] {
							all += w.Path + string(w.Data)
						}
						if strings.Contains(all, typedPassword) {
							t.Errorf("exit %d, want the login said and kept nowhere:\n%s", code, all)
						}
						unread := slices.Contains(leftOut[form], strings.TrimPrefix(run[len(run)-2], "--"))
						if !unread && (code != exit.Usage || len(j.runs()) > 0 || len(j.sc.out.Writes) > before) {
							t.Errorf("exit %d, %d runs, %d writes, want a usage error that writes nothing:\n%s", code, len(j.runs()), len(j.sc.out.Writes)-before, all)
						}
					})
				}
			}
		}
	}
}

// TestInitBesideAnotherRunSaysNoLogin: init that ends on another run, one that
// writes the folder now or one left open, says and records no login given as a
// flag that its form leaves out of its lines, though it repeats its own command.
//
// Risk: the command to type again holds what no form judged.
func TestInitBesideAnotherRunSaysNoLogin(t *testing.T) {
	t.Parallel()
	forms := map[string]struct {
		others []string
		start  func(args ...string) *journalProcess
	}{
		"a rulebook": {projectOnly()[1:], func(args ...string) *journalProcess {
			return initProcess(t, nil, append([]string{"--kind", "rulebook", "--name", "demo", "--owner", "team-a"}, args...)...)
		}},
		"a project": {rulebookOnly()[1:], func(args ...string) *journalProcess {
			j, _ := releasedInit(t, nil, append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"}, args...)...)
			return j
		}},
	}
	for name, c := range map[string]struct {
		open, held bool
		given      []string
		word       model.Word
	}{
		"a run left open":                  {open: true, word: model.NotReady},
		"a run that writes":                {open: true, held: true, word: model.Busy},
		"a run that writes, applied":       {open: true, held: true, given: []string{"--apply"}, word: model.Busy},
		"the lock held, applied":           {held: true, given: []string{"--apply"}, word: model.Busy},
		"a run that writes, applied, json": {open: true, held: true, given: []string{"--apply", "--json"}, word: model.Busy},
	} {
		for form, f := range forms {
			for _, other := range f.others {
				t.Run(name+"/"+form+"/"+other, func(t *testing.T) {
					t.Parallel()
					j := f.start(append([]string{"--" + other, typedLogin}, c.given...)...)
					if c.open {
						extra, err := coreapi.ExtraBytes(model.RunExtra{Command: "gragas init", Plan: dig("p"), Engine: "t"})
						if err != nil {
							t.Fatal(err)
						}
						if _, err := j.p.World.FileJournal.Begin(j.root, "r1", extra); err != nil {
							t.Fatal(err)
						}
						j.sc.out.Kill(j.root)
					}
					if c.held {
						j.sc.out.HoldLock(j.root, model.RootLock, 5)
					}
					var log porttest.Fake
					var out strings.Builder
					j.p.Runs, j.p.Stdout = log.RunLog(), &out
					code := j.run()
					all := j.told() + sayOf(j) + out.String()
					if !slices.Contains(c.given, "--json") && j.sc.closing() != c.word {
						t.Errorf("exit %d, word %q, want %q:\n%s", code, j.sc.closing(), c.word, all)
					}
					if c.word == model.Busy && !strings.Contains(all, "gragas init --kind") {
						t.Errorf("want the command to type again:\n%s", all)
					}
					for _, r := range log.Runs {
						all += fmt.Sprintf("%+v", *r)
					}
					for _, r := range j.runs() {
						all += string(r.Extra)
					}
					if strings.Contains(all, typedPassword) {
						t.Errorf("exit %d, want the login said and kept nowhere:\n%s", code, all)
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
		if strings.Contains(all, typedPassword) || j.file("history.jsonl") != "" || j.file(storedAt) != storedRule {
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
			if code := j.run(); code != exit.Done || !strings.Contains(j.file(storedAt), link) {
				t.Errorf("exit %d, want the statement written:\n%s", code, j.told()+sayOf(j))
			}
		})
		t.Run("a source, "+link, func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t)
			j.sc.out.Seed(".", map[string]string{storedAt: storedRule, "history.jsonl": "", "rulebook.json": "{}\n", "sources.jsonl": ""})
			j.p.Args = []string{"source", "new", "--slug", "checks", "--source-kind", "guide", "--title", link, "--locator", link, "--attribution", link, "--apply"}
			if code := j.run(); code != exit.Done || strings.Count(j.file("sources.jsonl"), link) != 3 {
				t.Errorf("exit %d, want the source written with its three links:\n%s\n%s", code, j.told()+sayOf(j), j.file("sources.jsonl"))
			}
		})
		t.Run("a waiver, "+link, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
			if code := j.run(); code != exit.Done {
				t.Fatalf("init ends %d\n%s", code, j.told())
			}
			j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
			j.p.Args = []string{"waive", "std.errors.2", "--path", "internal/legacy", "--reason", link,
				"--waiver-owner", link, "--expiry", "2027-12-31", "--apply"}
			if code := j.run(); code != exit.Done || strings.Count(j.file(pinPath), link) != 2 {
				t.Errorf("exit %d, want the skip written with its two links:\n%s\n%s", code, j.told()+sayOf(j), j.file(pinPath))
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
		{"baseline", "old", "--count", typedLogin}, {"baseline", "old", "--count=" + typedLogin}, {"rule", typedLogin}, {"bind", typedLogin}, {"check", "--jsn", typedLogin},
		{"bind", "go.style.1", "lint", "x", "--rung", "1", "--run-point", "commit", "--option", typedLogin},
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
	j := newJournal(t, nil, "waive", "go.style.1", "--waiver-owner", "https://host.example/x?id=3", "--reasn", "x")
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
