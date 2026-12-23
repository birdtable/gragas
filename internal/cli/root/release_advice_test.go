package root

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// saidIn is the run of r with only list hiding words, and all it said, with
// the angle brackets of a document as they are read.
func saidIn(t *testing.T, r *typedRun, list string) (code int, said string) {
	t.Helper()
	drawn, told, shown := len(r.sc.output()), len(r.sc.diag.Said), len(sayOf(r.journalProcess))
	r.out.Reset()
	names := filepath.Join(t.TempDir(), "names")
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
