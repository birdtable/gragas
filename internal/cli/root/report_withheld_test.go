package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// oneChapter is assets whose handbook is one chapter of steps.
type oneChapter struct{ port.Assets }

func (oneChapter) List(string) ([]string, error) { return []string{"handbook/steps.md"}, nil }
func (oneChapter) Read(string) ([]byte, error) {
	return []byte("# Steps\n\nfirst\nsecond\nthird\n"), nil
}

// TestAReportWithALineWithheldIsABeginning: a command says its report line by
// line, and one read of the names list fails, each read of the run in turn.
// What is said is a beginning of the report and never one with a gap; where it
// is not whole, the run ends not ready and says so.
//
// Risk: lines that are pasted as they stand miss one that nobody sees is gone,
// under an ending that says done.
func TestAReportWithALineWithheldIsABeginning(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"version"}, {"handbook", "steps"}} {
		run := func(at int) (code int, lines []string, text string, reads int) {
			j := newJournal(t, nil, args...)
			j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
			j.p.Config.NamesFile, j.p.World.Owned = namesAt(), onceUnread{j.p.World.Owned, at, &reads}
			j.p.World.Assets = oneChapter{j.p.World.Assets}
			code = Execute(t.Context(), j.p)
			return code, j.sc.out.Said, j.sc.output() + strings.Join(j.sc.diag.Said, "\n"), reads
		}
		code, whole, text, reads := run(0)
		if code != exit.Done || len(whole) < 3 {
			t.Fatalf("%v: exit %d, %d lines:\n%s", args, code, len(whole), text)
		}
		begun := false
		for at := 1; at <= reads; at++ {
			code, lines, text, _ := run(at)
			if len(lines) > len(whole) || strings.Join(lines, "\n") != strings.Join(whole[:len(lines)], "\n") {
				t.Errorf("%v, read %d fails: the lines are no beginning of the report:\n%s", args, at, text)
			}
			if len(lines) == len(whole) {
				continue
			}
			begun = begun || len(lines) > 0
			if code != exit.NotReady || !strings.Contains(text, "the report is not shown whole: the names file could not be read") {
				t.Errorf("%v, read %d fails: exit %d, want %d and why:\n%s", args, at, code, exit.NotReady, text)
			}
		}
		if !begun {
			t.Errorf("%v: no read failed in the middle of the report", args)
		}
	}
}

// TestACutAnswerInAHookSaysWhatIsWithheld: a hook's cut answer is lines with no
// ending after them (query --hook), and what calls it reads those lines and an
// exit of 0: the line that says the rest is withheld stands in its place there.
//
// Risk: an answer cut short that reads as the whole.
func TestACutAnswerInAHookSaysWhatIsWithheld(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		s      session
		always bool // every read from the second fails
		said   bool
		code   int
	}{
		"no ending":               {session{}, false, true, exit.NotReady},
		"no ending, still unread": {session{}, true, false, exit.NotReady},
		"an ending":               {session{ended: &ending{}}, false, false, exit.Done},
		"its failure":             {session{died: "no"}, false, false, exit.Done},
	} {
		j, read := newJournal(t, nil, "query"), 0
		j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
		j.p.Config.NamesFile, j.p.World.Owned = namesAt(), onceUnread{j.p.World.Owned, 2, &read}
		if c.always {
			j.p.World.Owned = unreadFrom{j.p.World.Owned.(onceUnread).Owned, 2, &read}
		}
		s := c.s
		s.p = j.p
		for _, line := range []string{"first", "second", "third"} {
			kitSession{&s}.Say(line)
		}
		code, text := s.unended(exit.Done), strings.Join(j.sc.out.Said, "\n")
		want := "first"
		if c.said {
			want += "\nthe report is not shown whole: the names file could not be read"
		}
		if told := len(j.sc.diag.Said) > 0; told != c.always {
			t.Errorf("%s: standard error told %v, want %v: %q", name, told, c.always, j.sc.diag.Said)
		}
		if code != c.code || !strings.HasPrefix(text, want) || strings.Contains(text, "not shown") != c.said || strings.Contains(text, "third") {
			t.Errorf("%s: exit %d, want %d, and %q:\n%s", name, code, c.code, want, text)
		}
	}
}

// TestAProvesHintsAreABeginning: prove says a hint for a tool that does not say
// which files it read and one for each side it has no sandbox for, and one read
// of the names list fails, each read of the run in turn. The hints said are a
// beginning of them all; where they are not whole, the run ends not ready and
// says so.
//
// Risk: a hint is gone and the one after it stands, so nobody looks for it.
func TestAProvesHintsAreABeginning(t *testing.T) {
	t.Parallel()
	run := func(at int) (code int, hints []string, text string, reads int) {
		r := proving(t, "--apply", "--level", "sandboxed")
		r.sc.out.SeedOutside(namesAt(), "elsewhere\n")
		r.sc.out.SandboxMissing(model.Sandboxed)
		r.p.Config.NamesFile, r.p.World.Owned = namesAt(), onceUnread{r.p.World.Owned, at, &reads}
		code = r.run()
		return code, r.sc.out.Said, r.told() + sayOf(r.journalProcess), reads
	}
	code, whole, text, reads := run(0)
	if len(whole) < 2 {
		t.Fatalf("exit %d, %d hints, want two or more:\n%s", code, len(whole), text)
	}
	cut := 0
	for at := 1; at <= reads; at++ {
		code, hints, text, _ := run(at)
		if len(hints) > len(whole) || !slices.Equal(hints, whole[:len(hints)]) {
			t.Errorf("read %d fails: the hints are no beginning of them all:\n%q\nwant one of\n%q", at, hints, whole)
		}
		if len(hints) == len(whole) {
			continue
		}
		cut++
		if code == exit.Done || !strings.Contains(text, "the names file could not be read") {
			t.Errorf("read %d fails: exit %d, want a run that is not done and why:\n%s", at, code, text)
		}
	}
	if cut < 2 {
		t.Errorf("%d runs have a hint withheld, want one for each hint", cut)
	}
}
