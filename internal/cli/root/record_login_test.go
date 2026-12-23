package root

import (
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// waiving is a command that takes free words: a rule's id and a reason.
func waiving(id string, reason ...string) []string {
	return append(append([]string{"waive", id, "--path", "internal/legacy"}, reason...), "--apply")
}

// TestARunsRecordKeepsNoLogin: a login in any argument, with a scheme before it
// or none, alone or in a sentence, is in no part of the run's record and in
// nothing the run says, and the rest of the command is recorded: a flag keeps
// its name. A run that ends before its record says in words to run it again.
//
// Risk: a password typed in a reason stays in the state folder.
func TestARunsRecordKeepsNoLogin(t *testing.T) {
	t.Parallel()
	const id, hid = "std.errors.2", "(not shown)"
	// an argument that begins as an address is left out by words of its own
	oneWord := strings.NewReplacer("(not shown: it may hold a login)", hid)
	for spelt, login := range map[string]string{
		"no scheme":  "someone:zq12pw@host.example/r",
		"a scheme":   "https://someone:zq12pw@host.example/r",
		"two at-s":   "someone:zq@12pw@host.example/r",
		"an = in it": "someone:zq12pw=@host.example/r",
	} {
		for where, c := range map[string]struct {
			args []string
			kept string
		}{
			"an argument":              {waiving(login, "--reason", "Old code."), "waive " + hid + " --path internal/legacy --reason Old code. --apply"},
			"a flag's value":           {waiving(id, "--reason", login), "--reason " + hid + " --apply"},
			"a flag's value, one word": {waiving(id, "--reason="+login), "--reason=" + hid + " --apply"},
			"a sentence":               {waiving(id, "--reason", "Old code, see "+login+" for it."), "--reason " + hid + " --apply"},
			"a sentence, one word":     {waiving(id, "--reason=Old code, see "+login+" for it."), "--reason=" + hid + " --apply"},
		} {
			for _, held := range []bool{false, true} {
				for _, asJSON := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/held %t/json %t", spelt, where, held, asJSON), func(t *testing.T) {
						t.Parallel()
						args := c.args
						if asJSON {
							args = append([]string{"--json"}, args...)
						}
						j := newJournal(t, nil, args...)
						var log porttest.Fake
						var out strings.Builder
						j.p.Runs, j.p.Stdout = log.RunLog(), &out
						if held {
							j.p.World.Lock = refusingRunLock{err: fmt.Errorf("no: %w", port.ErrHeld)}
						}
						code := j.run()
						said := j.told() + sayOf(j) + out.String()
						switch {
						case held && (code != exit.Busy || !strings.Contains(said, "then run this again: "+addressLeftOut)):
							t.Errorf("exit %d, want %d and the command to run again said in words:\n%s", code, exit.Busy, said)
						case !held && len(log.Runs) != 1:
							t.Fatalf("%d runs in the log, want one\n%s", len(log.Runs), said)
						case !held:
							if got := oneWord.Replace(strings.Join(log.Runs[0].Argv, " ")); !strings.HasSuffix(got, c.kept) {
								t.Errorf("recorded %q, want it to end %q", got, c.kept)
							}
							said += fmt.Sprintf("%+v", *log.Runs[0])
						}
						for _, part := range []string{"someone", "zq", "12pw"} {
							if strings.Contains(said, part) {
								t.Errorf("%q of the login is said or recorded:\n%s", part, said)
							}
						}
					})
				}
			}
		}
	}
}

// TestARunsRecordKeepsOrdinaryWordsAsTyped: words with a colon or an @ that are
// no login are recorded as they were typed.
//
// Risk: the record of a run no longer says what was run.
func TestARunsRecordKeepsOrdinaryWordsAsTyped(t *testing.T) {
	t.Parallel()
	for _, reason := range []string{
		"Old code: ask ann@host.example at 10:30.", "see https://host.example/r?q=a", "std@1.2.3 and npm:alias@1.2.3",
		"localhost:8080", "ssh://git@host.example/a", word(t, "drive-path"), "a:b", "",
	} {
		for how, args := range map[string][]string{"two words": waiving("std.errors.2", "--reason", reason), "one word": waiving("std.errors.2", "--reason="+reason)} {
			j := newJournal(t, nil, args...)
			var log porttest.Fake
			j.p.Runs = log.RunLog()
			j.run()
			if len(log.Runs) != 1 {
				t.Fatalf("%d runs in the log, want one\n%s", len(log.Runs), j.told())
			}
			if got, want := fmt.Sprintf("%q", log.Runs[0].Argv), fmt.Sprintf("%q", append([]string{"gragas"}, args...)); got != want {
				t.Errorf("%s: recorded %s, want %s", how, got, want)
			}
		}
	}
}

// TestAKeptCommandWithALoginIsSaidInWords: journal list and journal recover say
// a run whose command holds a login without that command, on the screen, under
// --json and in the record of the recovery, and the journal keeps it as it was.
//
// Risk: a login typed once is said again by every later listing, or a command
// with a word cut out of it is typed as it stands.
func TestAKeptCommandWithALoginIsSaidInWords(t *testing.T) {
	t.Parallel()
	const command = "gragas waive std.errors.2 --reason 'see someone:zq12pw@host.example/r' --apply"
	const words = "a command not shown, as it holds a login"
	for _, typed := range [][]string{{"journal", "list"}, {"journal", "recover"}, {"journal", "recover", "--apply"}} {
		for _, asJSON := range []bool{false, true} {
			args, change := typed, "roll back run r1 ("+words+")"
			if asJSON { // its answer is a document, with no line for a change
				args, change = append([]string{"--json"}, typed...), ""
			}
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				t.Parallel()
				j := newJournal(t, map[string]string{"a.txt": "old"}, args...)
				extra, err := coreapi.ExtraBytes(model.RunExtra{Command: command, Plan: dig("p"), Engine: "t"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := j.p.World.FileJournal.Begin(j.root, "r1", extra); err != nil {
					t.Fatal(err)
				}
				j.sc.out.Kill(j.root)
				var log porttest.Fake
				var out strings.Builder
				j.p.Runs, j.p.Stdout = log.RunLog(), &out
				code := j.run()
				said := j.told() + sayOf(j) + out.String()
				if !strings.Contains(said, words) {
					t.Errorf("exit %d, and it does not say %q:\n%s", code, words, said)
				}
				if args[len(args)-1] == "--apply" {
					if len(log.Runs) != 1 || strings.Join(log.Runs[0].Changes, "\n") != change {
						t.Fatalf("exit %d, %d runs recorded, want one with the change %q\n%s", code, len(log.Runs), change, said)
					}
					said += fmt.Sprintf("%+v", *log.Runs[0])
				}
				for _, part := range []string{"someone", "zq12pw", "not shown:"} {
					if strings.Contains(said, part) {
						t.Errorf("%q is said or recorded:\n%s", part, said)
					}
				}
				runs := j.runs()
				if len(runs) == 0 || coreapi.ExtraOf(runs[len(runs)-1]).Command != command {
					t.Errorf("the journal holds %+v, want the command as it was", runs)
				}
			})
		}
	}
}

// TestAListedPlanThatIsNoDigestIsNotCut: journal list cuts a digest alone for
// its table, and says any other text of a record's plan with no login and no
// listed name in it.
//
// Risk: a part of a password or of a listed name is printed.
func TestAListedPlanThatIsNoDigestIsNotCut(t *testing.T) {
	t.Parallel()
	const plan = "build zorbquux someone:zq12pw@host.example"
	for _, asJSON := range []bool{false, true} {
		args := []string{"journal", "list"}
		if asJSON {
			args = append([]string{"--json"}, args...)
		}
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			j := newJournal(t, map[string]string{"a.txt": "old"}, args...)
			j.sc.out.SeedOutside(namesAt(), "zorbquux\n")
			j.p.Config.NamesFile = namesAt()
			extra, err := coreapi.ExtraBytes(model.RunExtra{Command: "gragas sync", Plan: plan, Engine: "t"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := j.p.World.FileJournal.Begin(j.root, "r1", extra); err != nil {
				t.Fatal(err)
			}
			j.sc.out.Kill(j.root)
			var out strings.Builder
			j.p.Stdout = &out
			code := j.run()
			said := j.told() + sayOf(j) + out.String()
			if !strings.Contains(said, "r1") {
				t.Fatalf("exit %d, and the run is not listed:\n%s", code, said)
			}
			for _, part := range []string{"zorb", "someone", "zq12"} {
				if strings.Contains(said, part) {
					t.Errorf("%q is said:\n%s", part, said)
				}
			}
		})
	}
}

// notItsOwner is a file journal whose open run another account owns.
type notItsOwner struct{ port.FileJournal }

func (notItsOwner) Recover(model.Root) error { return fmt.Errorf("the folder: %w", port.ErrNotOwner) }

// TestARunLeftOpenIsNamedWithoutItsLogin: whatever names a run left open, or one
// that writes now, says in words that its command holds a login, and gives no
// part of that command, on the screen, under --json and in the record of the run
// that ends on it.
//
// Risk: a command with a word cut out of it is typed as it stands.
func TestARunLeftOpenIsNamedWithoutItsLogin(t *testing.T) {
	t.Parallel()
	const command = "gragas waive go.style.9 --reason 'see someone:zq12pw@host.example/r' --apply"
	const words = "run r1 (a command not shown, as it holds a login)"
	recovering := []string{"journal", "recover", "--apply"}
	for name, c := range map[string]struct {
		args                 []string // none is a waiver
		apply, held, foreign bool
		word                 model.Word
	}{
		"a plan over it":                      {word: model.NotReady},
		"a plan while it writes":              {held: true, word: model.Busy},
		"a write that can't roll it back":     {apply: true, word: model.Failed},
		"a write in another account's folder": {apply: true, foreign: true, word: model.Refused},
		"a recovery that can't roll it back":  {args: recovering, word: model.Failed},
		"a recovery in another's folder":      {args: recovering, foreign: true, word: model.Refused},
		"a reading command while it writes":   {args: []string{"validate"}, held: true, word: model.Busy},
	} {
		for _, asJSON := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/json %t", name, asJSON), func(t *testing.T) {
				t.Parallel()
				j := waiveIn(t, "Old code.")
				args := j.p.Args
				if c.args != nil {
					args = c.args
				}
				if c.apply {
					args = append(args, "--apply")
				}
				if asJSON {
					args = append([]string{"--json"}, args...)
				}
				j.p.Args = args
				before := len(j.told())
				extra, err := coreapi.ExtraBytes(model.RunExtra{Command: command, Plan: dig("p"), Engine: "t"})
				if err != nil {
					t.Fatal(err)
				}
				ch, err := j.p.World.FileJournal.Begin(j.root, "r1", extra)
				if err != nil {
					t.Fatal(err)
				}
				if err := ch.Replace("a.txt", []byte("half"), ""); err != nil {
					t.Fatal(err)
				}
				j.sc.out.Kill(j.root)
				// changed since, so it can't be rolled back
				j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"), "a.txt": "changed"})
				if c.held {
					j.sc.out.HoldLock(j.root, model.RootLock, 5)
				}
				if c.foreign {
					j.p.World.FileJournal = notItsOwner{j.p.World.FileJournal}
				}
				var log porttest.Fake
				var out strings.Builder
				j.p.Runs, j.p.Stdout = log.RunLog(), &out
				log.RunLog().Begin("runs.jsonl", nil, "") // init's own, so the next id is free
				code := j.run()
				said := j.told()[before:] + out.String()
				if !strings.Contains(said, words) || j.sc.closing() != c.word && !asJSON {
					t.Errorf("exit %d, want it to end %q and say %q:\n%s", code, c.word, words, said)
				}
				for _, run := range log.Runs {
					said += fmt.Sprintf("\nrecorded %+v", *run)
				}
				for _, part := range []string{"someone:", "zq12pw", "go.style.9", "not shown:"} {
					if strings.Contains(said, part) {
						t.Errorf("%q is said or recorded:\n%s", part, said)
					}
				}
			})
		}
	}
}

// TestALineOfAChangeHoldsNoLogin: a path with a login in it is hidden in the
// line a person reads, in the answer's changes and in the run's record, and the
// verb and the words around it stand.
//
// Risk: a caller hands a change line a path nobody judged.
func TestALineOfAChangeHoldsNoLogin(t *testing.T) {
	t.Parallel()
	const typed, want = "the copy of someone:zq12pw@host.example/r here", "the copy of (not shown: it may hold a login) here"
	for _, applied := range []bool{false, true} {
		j := newJournal(t, nil, "check")
		j.sc.out.Seed(".", nil)
		held, err := j.p.World.Lock.Take(t.Context(), ".", model.RunLock)
		if err != nil {
			t.Fatal(err)
		}
		var log porttest.Fake
		s := &session{p: j.p, applied: applied, rec: &recorder{lock: j.p.World.Lock, held: held, ctx: t.Context(), h: log.RunLog().Begin("runs.jsonl", nil, "")}}
		for i, said := range []string{s.change("remove", typed), s.changeShown("remove", typed, "it"), s.changeShown("remove", "it", typed)} {
			shown := []string{want, "it", want}[i]
			if !strings.HasSuffix(said, " "+shown) || !strings.Contains(said, "remove") || s.changes[i] != "remove "+shown {
				t.Errorf("applied %t: said %q, answered %q, want both to end %q", applied, said, s.changes[i], shown)
			}
		}
		recorded := strings.Join(log.Runs[0].Changes, "\n")
		if want := "remove " + want + "\nremove " + want + "\nremove it"; applied && recorded != want || !applied && recorded != "" {
			t.Errorf("applied %t: recorded %q, want %q where it writes and nothing where it does not", applied, recorded, want)
		}
	}
}

// TestAFolderThatReadsAsALoginIsLeftOutOfALine: a Windows path whose second
// folder begins with an @ has the form of a user, a password and a host, so a
// line of a change and the record of a run leave it out; the same path below a
// folder of the project is said as it is.
//
// Risk: a change line that names no path is found by a person first.
func TestAFolderThatReadsAsALoginIsLeftOutOfALine(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]string{
		word(t, "drive-scoped"):       "(not shown: it may hold a login)",
		word(t, "drive-scoped-below"): word(t, "drive-scoped-below"),
		"node_modules/@types/node":    "node_modules/@types/node",
	} {
		s := &session{}
		if said := s.change("remove", path); !strings.HasSuffix(said, " "+want) || s.changes[0] != "remove "+want {
			t.Errorf("%s: said %q, answered %q, want both to end %q", path, said, s.changes[0], want)
		}
		kept := path
		if want != path {
			kept = "(not shown)"
		}
		if got, left := coreapi.KeptArgs([]string{"gragas", "check", path}, nil, nil); got[2] != kept || left != (want != path) {
			t.Errorf("%s: recorded %q, want %q", path, got[2], kept)
		}
	}
}

// TestACacheListingToRunAgainIsSaidInWords: a cache listing that is refused,
// typed with a login in an argument, says in words to run it again and gives no
// line with a word left out.
//
// Risk: a line with a word cut out of it is typed as it stands.
func TestACacheListingToRunAgainIsSaidInWords(t *testing.T) {
	t.Parallel()
	for _, typed := range []string{"https://someone:zq12pw@host.example/s.yaml", "someone:zq12pw@host.example/s.yaml"} {
		j := newJournal(t, nil, "--config", typed, "cache", "list")
		j.sc.out.Seed(fakeState(), nil)
		j.sc.out.Seed(fakeCache(), nil)
		j.p.World.FileJournal = carriedJournal{j.p.World.FileJournal}
		code := j.run()
		said := j.told() + sayOf(j)
		if code != exit.Refused || !strings.Contains(said, carriedFix+addressLeftOut) || strings.Contains(said, "zq12pw") || strings.Contains(said, "--config") {
			t.Errorf("%s: exit %d, want %d and the command to run again said in words:\n%s", typed, code, exit.Refused, said)
		}
	}
}
