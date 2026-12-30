package root

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// loginSaid is what an error quotes: a login with no scheme before it, whose
// host is a listed name where a run has a list.
const loginSaid = "open a/x: someone:zq12pw@zorbquux/r refused"

// opensUntil is a tree whose open number at fails, saying a login.
type opensUntil struct {
	port.Tree
	at, opened *int
}

func (o opensUntil) Open(dir string) (model.Root, error) {
	*o.opened++
	if *o.opened == *o.at {
		return "", errors.New(loginSaid)
	}
	return o.Tree.Open(dir)
}

// TestNoRunThatFailsSaysOrRecordsALogin: a command whose folder does not open,
// at any of the times it opens one, says why without the login the error quotes:
// on the screen, on standard error, under --json and in the run's record, with a
// names list and with none.
//
// Risk: a password in an error's text stays in a build's log, or in the state
// folder.
func TestNoRunThatFailsSaysOrRecordsALogin(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"docs"}, {"fetch", "--apply"}, {"upgrade", "--apply"}, {"journal", "recover", "--apply"}} {
		for _, list := range []bool{false, true} {
			for _, asJSON := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, list %t, json %t", strings.Join(args, " "), list, asJSON), func(t *testing.T) {
					t.Parallel()
					hidden, recorded := 0, 0
					for at := 1; ; at++ {
						said, record, opened := opensAndFails(t, args, list, asJSON, at)
						if opened < at {
							break // it opens no folder that often
						}
						for _, part := range []string{"zq12pw", "someone"} {
							if strings.Contains(said+record, part) {
								t.Errorf("open %d: %q of the login is said:\n%s\nrecorded:\n%s", at, part, said, record)
							}
						}
						hidden += strings.Count(said, "it may hold a login")
						recorded += strings.Count(record, "it may hold a login")
					}
					if hidden == 0 || (args[len(args)-1] == "--apply" && recorded == 0) {
						t.Errorf("a hidden login is said %d times and recorded %d times", hidden, recorded)
					}
				})
			}
		}
	}
}

// opensAndFails runs args in a fetched project where open number at fails, and
// is what the run said, what it recorded and how often it opened a folder.
func opensAndFails(t *testing.T, args []string, list, asJSON bool, at int) (said, record string, opened int) {
	t.Helper()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	if list {
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = namesAt()
	}
	var out strings.Builder
	var log porttest.Fake
	before, shown := len(j.told()), len(sayOf(j))
	j.p.World.Tree = opensUntil{j.p.World.Tree, &at, &opened}
	j.p.Args, j.p.Stdout, j.p.Runs = args, &out, log.RunLog()
	if asJSON {
		j.p.Args = append([]string{"--json"}, args...)
	}
	j.run()
	for _, r := range log.Runs {
		record += fmt.Sprintf("%+v\n", *r)
	}
	return j.told()[before:] + sayOf(j)[shown:] + out.String(), record, opened
}

// TestALineToTypeWithALoginIsNotGiven: an ending whose line to type, or one step
// of it, holds a login gives the command's help and says why; one whose next is
// advice keeps its words, the login hidden. An ending that asks for its words
// apart does the same.
//
// Risk: a line with a hidden word is typed as it stands, or one that is no
// listed name is said to come whole without the list.
func TestALineToTypeWithALoginIsNotGiven(t *testing.T) {
	t.Parallel()
	const line = "gragas fetch --from someone:zq12pw@host.example/r"
	for _, list := range []string{"", namesAt()} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = list
		s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}}
		for how, hide := range map[string]func(ending) ending{"masked": s.masked, "apart": s.apart} {
			for what, e := range map[string]ending{"a next": {what: "stopped", next: line}, "a step": {what: "stopped", steps: []string{"make room", line}}} {
				got := hide(e)
				if got.what != "stopped"+hiddenLogin || got.next != "gragas --help" || got.steps != nil {
					t.Errorf("list %q, %s, %s: %+v", list, how, what, got)
				}
			}
			got := hide(ending{what: "stopped", next: "ask who owns someone:zq12pw@host.example/r for it", prose: true})
			if got.what != "stopped" || got.next != "ask who owns (not shown: it may hold a login) for it" {
				t.Errorf("list %q, %s, advice: %+v", list, how, got)
			}
			if got := hide(ending{next: line, said: line}); strings.Contains(got.said, "zq12pw") && how == "masked" {
				t.Errorf("list %q, %s: the line the sentence says is %q", list, how, got.said)
			}
		}
	}
}

// TestACrashSaysNoLogin: a panic's text with a login that has no scheme is said
// and kept without it, in the trace, in the ending and as the run's failure.
func TestACrashSaysNoLogin(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "check")
	s := &session{p: j.p, running: &cobra.Command{Use: "gragas"}, rec: &recorder{}}
	s.crashed(t.Context(), loginSaid, []byte("at a/x\n"), nil, nil)
	said := j.sc.output() + strings.Join(j.sc.diag.Said, "\n") + s.ended.what
	if strings.Contains(said, "zq12pw") || strings.Count(said, "it may hold a login") != 3 {
		t.Errorf("said:\n%s", said)
	}
}

// TestAFailureWithNoEndingSaysAndRecordsNoLogin: a run that dies with no closing
// word, and a change that fails, say why without the login, and the record of
// the first holds what was said. The login goes before the listed name in it.
func TestAFailureWithNoEndingSaysAndRecordsNoLogin(t *testing.T) {
	t.Parallel()
	const want = "open a/x: (not shown: it may hold a login) refused"
	for _, list := range []string{"", namesAt()} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), endingsList)
		j.p.Config.NamesFile = list
		var log porttest.Fake
		j.sc.out.Seed(".", nil)
		held, err := j.p.World.Lock.Take(t.Context(), ".", model.RunLock)
		if err != nil {
			t.Fatal(err)
		}
		s := &session{p: j.p, rec: &recorder{lock: j.p.World.Lock, held: held, h: log.RunLog().Begin("runs.jsonl", nil, "")}}
		planHost{s}.Fault(errors.New(loginSaid))
		s.finish(t.Context(), s.die("%s", loginSaid))
		if said := strings.Join(j.sc.diag.Said, "\n"); said != "error: "+want+"\nerror: "+want {
			t.Errorf("list %q: said:\n%s", list, said)
		}
		if got := log.Runs[0].What; got != want {
			t.Errorf("list %q: recorded %q, want %q", list, got, want)
		}
	}
}

// TestAPathTakenFromBeneathAnErrorSaysNoLogin: an ending made of a path that
// errors.As takes out of an error, past the text that hides it, hides it again.
func TestAPathTakenFromBeneathAnErrorSaysNoLogin(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "check")
	err := fmt.Errorf("not read: %w", &coreapi.ParentError{Msg: "someone:zq12pw@host.example/r is not there"})
	got := (&session{p: j.p}).masked(ending{word: model.Failed, what: coreapi.Reason(err)})
	if got.what != "(not shown: it may hold a login) is not there" {
		t.Errorf("the ending says %q", got.what)
	}
}

// TestHelpRepeatsNoLogin: words given to help that are no command and no topic
// are said back without the login among them.
//
// Risk: a line typed with help before it puts a password on the screen.
func TestHelpRepeatsNoLogin(t *testing.T) {
	t.Parallel()
	for name, words := range map[string][]string{
		"an address, alone":     {typedLogin},
		"an address after one":  {"nope", typedLogin},
		"after a command":       {"check", typedLogin},
		"no scheme":             {"nope", bareLogin},
		"a host of one label":   {"nope", "someone:" + typedPassword + "@db"},
		"under --json, a login": {"nope", "--json", bareLogin},
	} {
		j := newJournal(t, nil, append([]string{"help"}, words...)...)
		var out strings.Builder
		j.p.Stdout = &out
		code := j.run()
		if all := j.told() + sayOf(j) + out.String(); all == "" || strings.Contains(all, typedPassword) {
			t.Errorf("%s: exit %d, want help that repeats nothing of the login:\n%s", name, code, all)
		}
	}
}
