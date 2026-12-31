package root

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"

	"github.com/spf13/cobra"
)

// saidIn is the run of r with only list hiding words, and all it said, with
// the angle brackets of a document as they are read.
func saidIn(t *testing.T, r *typedRun, list string) (code int, said string) {
	t.Helper()
	drawn, told, shown := len(r.sc.output()), len(r.sc.diag.Said), len(sayOf(r.journalProcess))
	r.out.Reset()
	names := filepath.Join(testenv.TempDir(t), "names")
	r.sc.out.SeedOutside(names, list)
	r.p.Config.NamesFile = names
	code = r.run()
	all := r.sc.output()[drawn:] + strings.Join(r.sc.diag.Said[told:], "\n") + sayOf(r.journalProcess)[shown:] + r.out.String()
	return code, strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(all)
}

// TestAReleaseTagRefusedKeepsItsAdviceAndGivesNoLineWithAHiddenWord: a folder
// that is no release is refused with advice, which keeps its words with a
// listed one hidden; a tag that is there is refused with the line that shows
// it, which gives way to the command's help. With another word listed, each is
// said whole.
//
// Risk: git show given with <name> in it, or advice lost for a word of its
// own.
func TestAReleaseTagRefusedKeepsItsAdviceAndGivesNoLineWithAHiddenWord(t *testing.T) {
	t.Parallel()
	const typed = "/out/a"
	for name, c := range map[string]struct {
		tagged       bool
		list         string
		whole, under string
	}{
		"advice": {false, "folder\n", "writes a release folder; tag the folder it wrote", "writes a release <name>; tag the <name> it wrote"},
		"a line": {true, "^v1\\.2\\.0$\n", "git show v1.2.0", "gragas release tag --help"},
	} {
		for _, mode := range [][]string{{"--apply"}, {"--apply", "--json"}} {
			for list, want := range map[string]string{"elsewhere\n": c.whole, c.list: c.under} {
				made := releasing(t, typed, "release", "--releases", typed, "--apply")
				if code := made.run(); code != exit.Done {
					t.Fatalf("control: release ends %d\n%s", code, made.told())
				}
				at := model.Root(typedRoot)
				if c.tagged {
					in, err := made.p.World.Tree.OpenIn(typedRoot, "1.2.0")
					if err != nil {
						t.Fatal(err)
					}
					at = in
				}
				r := typedAs(made.journalProcess, typed, at)
				r.p.Args = slices.Concat([]string{"release", "tag", typed}, mode)
				if c.tagged {
					if code := r.run(); code != exit.Done {
						t.Fatalf("control: the first tag ends %d\n%s", code, r.told())
					}
				}
				code, said := saidIn(t, r, list)
				if code != exit.Refused || !strings.Contains(said, want) || strings.Contains(said, "git show <name>") {
					t.Errorf("%s %v under %q: exit %d, want %q:\n%s", name, mode, list, code, want, said)
				}
			}
		}
	}
}

// TestAReleaseRefusedInItsWriteSaysNothingWasWrittenInItsDocument: under
// --json, whichever read of the names list is the first to fail, a release
// whose folder is there or is held ends on a document that says the list and
// that nothing was written, and never that it was applied.
//
// Risk: a job looks for a half-made release that was never begun.
func TestAReleaseRefusedInItsWriteSaysNothingWasWrittenInItsDocument(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(*typedRun){
		"a release that is there": func(r *typedRun) {
			if err := r.p.World.Writer.Replace(typedRoot, "1.2.0/a", []byte("a\n")); err != nil {
				r.t.Fatal(err)
			}
		},
		"a folder that is held": func(r *typedRun) { r.sc.out.HoldLock(typedRoot, model.RootLock, clock) },
	} {
		unread := 0
		for at := 1; ; at++ {
			r := releasing(t, "/out/a", "release", "--releases", "/out/a", "--apply", "--json")
			read := 0
			r.p.World.Owned = unreadFrom{r.p.World.Owned, at, &read}
			spoil(r)
			code, said := saidIn(t, r, "elsewhere\n")
			if read < at {
				break
			}
			if !strings.Contains(said, "the names file could not be read") {
				continue
			}
			unread++
			if code == exit.Done || !strings.Contains(said, "nothing was written") || strings.Contains(said, `"apply": true`) || strings.Contains(said, "may have been made") {
				t.Errorf("%s, the list fails from read %d: exit %d:\n%s", name, at, code, said)
			}
		}
		if unread < 2 {
			t.Errorf("control: %s: the list's fault is said %d times, want one before the write and one in it", name, unread)
		}
	}
}

// TestAnEndingWithNoReportSaysNoneIsMissing: where the names list cannot be
// read, once or at every read, a run that would end done ends not ready, with a
// block to draw and with none, and says the list. Only one with a block or a SARIF
// document says that the report is not shown. A refusal keeps its word.
//
// Risk: a job takes a run for done whose words were never held to the list, or a
// person looks for a report that never was.
func TestAnEndingWithNoReportSaysNoneIsMissing(t *testing.T) {
	t.Parallel()
	const unread, missing = "the names file could not be read", "the report is not shown"
	for name, lead := range map[string][]model.Block{"no block": nil, "a block": {model.Heading{Text: "h"}}, "a SARIF document": nil} {
		sarif := name == "a SARIF document"
		for ends, c := range map[string]struct {
			end  kit.Ending
			code int
		}{
			"done":    {kit.Ending{Word: model.Done, What: "nothing to do", Lead: lead}, exit.NotReady},
			"refused": {kit.Ending{Word: model.Refused, What: "no", Next: "gragas status", Lead: lead}, exit.Refused},
		} {
			for _, always := range []bool{false, true} {
				j := newJournal(t, nil, "check")
				j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
				read, owned := 0, j.p.World.Owned
				j.p.Config.NamesFile, j.p.World.Owned = namesAt(), onceUnread{owned, 1, &read}
				if always {
					j.p.World.Owned = unreadFrom{owned, 1, &read}
				}
				code := kitSession{&session{p: j.p, sarif: sarif, running: &cobra.Command{Use: "check"}}}.End(c.end)
				text := j.sc.output() + strings.Join(j.sc.diag.Said, "\n")
				for _, screen := range j.sc.diag.Shown { // under --sarif
					text += said(screen)
				}
				// with every read failing the list is said alone
				report, list := (lead != nil || sarif) && !always, lead != nil || sarif || always || ends == "done"
				if code != c.code || strings.Contains(text, missing) != report || strings.Contains(text, unread) != list {
					t.Errorf("%s, %s, every read fails %v: exit %d, want %d:\n%s", name, ends, always, code, c.code, text)
				}
			}
		}
	}
}

// TestAFaultsLineGivesHelpAndAnEndingsAdviceStands: in the document, the line
// of a failure with no ending gives way to the help where a word of it is
// hidden, and an ending's advice, held to the list as it ended, keeps its
// words.
//
// Risk: a line with <name> in it read from next, or advice hidden once and
// then taken away.
func TestAFaultsLineGivesHelpAndAnEndingsAdviceStands(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		s    *session
		want string
	}{
		"a fault's line":     {&session{fault: "no", faultNext: "gragas check zorbquux"}, "gragas --help"},
		"an ending's advice": {&session{ended: &ending{word: model.Failed, what: "no", next: "ask zorbquux", prose: true}}, "ask <name>"},
	} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside(namesAt(), "zorbquux\n")
		j.p.Config.NamesFile = namesAt()
		c.s.p, c.s.rec = j.p, &recorder{}
		r := result(c.s, c.s.newRoot(t.Context()), nil, nil, exit.Failed)
		if r.Next != c.want || r.Error == nil || r.Error.Hint != c.want {
			t.Errorf("%s: next %q, error %+v; want %q", name, r.Next, r.Error, c.want)
		}
	}
}
