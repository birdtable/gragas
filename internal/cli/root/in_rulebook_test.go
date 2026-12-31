package root

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

const pinsNothingHere = "this folder holds a rulebook, and gragas check reads no project's pin here"

// pinsByHand are pins with no lock that upgrade sends to init in a project: of a
// built release and of a tag that holds the rulebook's source, each as the file
// it is.
func pinsByHand(t *testing.T) map[string]map[string]string {
	t.Helper()
	pin := func(version string) string {
		return onePin(`"name":"demo","source":"`+lineFrom+`","version":"`+version+`"`, `"part:gone"`)
	}
	return map[string]map[string]string{
		"a built release":    {pinPath: pin("1.0.0")},
		"the rulebook's own": {pinPath: pin("0.8.0")},
		"no pin":             {},
	}
}

// bookSource is a tag of the rulebook made before gragas release.
func bookSource() map[string]string {
	return map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"}
}

// inFolderOf is a run of args in a repository that holds files and, at book, a
// rulebook, over the source of releasedInit with bookSource as its 0.8.0.
func inFolderOf(t *testing.T, files map[string]string, book string, args ...string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, nil)
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", bookSource())
	held := map[string]string{".git": gitFile, book: "x\n"}
	maps.Copy(held, files)
	j.sc.out.Seed(".", held)
	j.p.Args = args
	return j
}

// TestNoCommandMakesAProjectOfARulebooksFolder: in a folder that holds a
// rulebook.jsonl or a rulebook.yaml of its own, over each pin with no lock and
// over none, neither init --kind project nor upgrade names a line of init or
// writes a lock, and the pin stays. init ends not ready, and so does upgrade
// over a rulebook.yaml, with the same words. Over a rulebook.jsonl, which can
// name a base, upgrade with a pin asks which of the two moves, upgrade project
// ends not ready with init's words, and with no pin upgrade moves the
// rulebook's base, which here can't be read.
// Risk: upgrade names init, and init the folder, for ever; or init writes a pin
// that upgrade follows and check never reads.
func TestNoCommandMakesAProjectOfARulebooksFolder(t *testing.T) {
	t.Parallel()
	for name, pin := range pinsByHand(t) {
		for _, book := range []string{"rulebook.jsonl", "rulebook.yaml"} {
			runs := [][]string{{"init", "--kind", "project"}, {"upgrade"}}
			if book == "rulebook.jsonl" && len(pin) > 0 {
				runs = append(runs, []string{"upgrade", "project"})
			}
			for _, args := range runs {
				t.Run(name+", "+book+", "+strings.Join(args, " "), func(t *testing.T) {
					t.Parallel()
					code, word, says := exit.NotReady, model.NotReady, []string{pinsNothingHere}
					switch {
					case book != "rulebook.jsonl" || len(args) != 1:
					case len(pin) > 0:
						code, word, says = exit.Usage, model.Usage, []string{"upgrade rulebook or", "upgrade project"}
					default:
						says = []string{"the rulebook here could not be read", "gragas validate"}
					}
					j := inFolderOf(t, pin, book, args...)
					got := j.run()
					said := j.told() + sayOf(j)
					if got != code || j.sc.closing() != word || strings.Contains(said, "gragas init") {
						t.Errorf("exit %d, want %d and %s, with no line of init\n%s", got, code, word, said)
					}
					for _, want := range says {
						if !strings.Contains(said, want) {
							t.Errorf("the run does not say %q\n%s", want, said)
						}
					}
					for p, want := range pin {
						if j.file(p) != want {
							t.Errorf("%s was changed", p)
						}
					}
					if j.has(".gragas/lock.json") || len(pin) == 0 && j.has(pinPath) {
						t.Error("the run wrote into the folder")
					}
				})
			}
		}
	}
}

// TestInitAsksForAProjectWhereTheRulebookIsInItsOwnFolder: with a rulebook in
// rulebook/ and no pin, init says "already a rulebook" unless --kind says that
// the folder is a project, and it says so of --kind rulebook over a pin too.
func TestInitAsksForAProjectWhereTheRulebookIsInItsOwnFolder(t *testing.T) {
	t.Parallel()
	flags := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"}
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
		says  string
		code  int
	}{
		"no --kind, no pin":         {says: "already a rulebook", code: exit.NotReady},
		"--kind rulebook, no pin":   {args: []string{"--kind", "rulebook"}, says: "already a rulebook", code: exit.NotReady},
		"--kind rulebook and a pin": {files: map[string]string{pinPath: pinBody}, args: []string{"--kind", "rulebook"}, says: "already a rulebook", code: exit.NotReady},
		"--kind project, no pin":    {args: append([]string{"--kind", "project"}, flags...), says: "reads the project from then on", code: exit.Declined},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := inFolderOf(t, c.files, "rulebook/rulebook.jsonl", append([]string{"init"}, c.args...)...)
			if code := j.run(); code != c.code || !strings.Contains(j.told()+sayOf(j), c.says) {
				t.Errorf("exit %d, want %d, saying %q\n%s", code, c.code, c.says, j.told()+sayOf(j))
			}
			if j.has(".gragas/lock.json") {
				t.Error("the run wrote a lock")
			}
		})
	}
}

// TestInitStartsNoRulebookBesideTheOldLayout: over a rulebook in the old layout,
// format 2, init's rulebook form ends not ready before it asks for a name, says
// what is there and that no command brings it over, names no command, and writes
// nothing. A parts.yaml of the repository's own is no such rulebook, an identity
// file beside it is "already a rulebook", and the project form stays open.
// Risk: init makes an empty rulebook there, every command reads that one, and
// nothing says that the old rules are in none of it.
func TestInitStartsNoRulebookBesideTheOldLayout(t *testing.T) {
	t.Parallel()
	const old = " is a rulebook in the old layout, format 2, which this gragas does not read, and no command brings it over"
	book := []string{"--kind", "rulebook", "--name", "my-rules", "--owner", "me", "--apply"}
	project := []string{"--kind", "project", "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base"}
	for name, c := range map[string]struct {
		files []string
		args  []string
		says  string
		code  int
	}{
		"in rulebook/":                     {files: []string{"rulebook/parts.yaml"}, args: book, says: "rulebook/parts.yaml" + old, code: exit.NotReady},
		"in rulebook/, with no name given": {files: []string{"rulebook/parts.yaml"}, args: book[:2], says: "rulebook/parts.yaml" + old, code: exit.NotReady},
		"in the folder, with its sources":  {files: []string{"parts.yaml", "sources.yaml"}, args: book, says: "parts.yaml" + old, code: exit.NotReady},
		"in the folder, with its tools":    {files: []string{"parts.yaml", "tools.yaml"}, args: book, says: "parts.yaml" + old, code: exit.NotReady},
		"a parts list of another kind":     {files: []string{"parts.yaml"}, args: book, says: "files written", code: exit.Done},
		"an identity file beside it":       {files: []string{"rulebook/parts.yaml", "rulebook/rulebook.yaml"}, args: book, says: "already a rulebook", code: exit.NotReady},
		"the folder is to be a project":    {files: []string{"rulebook/parts.yaml"}, args: project, says: "and not the rulebook in rulebook/", code: exit.Declined},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			held := map[string]string{}
			for _, f := range c.files {
				held[f] = "x\n"
			}
			j := inFolderOf(t, held, c.files[0], append([]string{"init"}, c.args...)...)
			code := j.run()
			told := j.told() + sayOf(j)
			if code != c.code || !strings.Contains(told, c.says) {
				t.Errorf("exit %d, want %d, saying %q\n%s", code, c.code, c.says, told)
			}
			if strings.HasSuffix(c.says, old) && (strings.Contains(told, "gragas init") || !strings.Contains(told, "docs/format/README.md")) {
				t.Errorf("the next step names a command, or not the page\n%s", told)
			}
			if wrote := j.has("rulebook.json"); wrote != (c.code == exit.Done) {
				t.Errorf("a new rulebook was written: %v\n%s", wrote, told)
			}
		})
	}
}

// TestInitAndCheckReadOneFolderAlike: in a folder that keeps a rulebook in
// rulebook/ and has a pin with no lock, init goes the project's way, whichever
// pin it is, and check, run after it, reads that project and not the rulebook.
// The pin follows a part the release does not have: init, which nobody told that
// part now, leaves it, and check says what is wrong.
// Risk: init and check decide by two tests, and init makes what check ignores;
// or init refuses a pin for what check says of it.
func TestInitAndCheckReadOneFolderAlike(t *testing.T) {
	t.Parallel()
	pins := pinsByHand(t)
	for _, name := range []string{"a built release", "the rulebook's own"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := []string{"init", "--apply"}
			if name == "the rulebook's own" {
				args = slices.Insert(args, 1, "--version", "1.0.0")
			}
			j := inFolderOf(t, pins[name], "rulebook/rulebook.jsonl", args...)
			if code := j.run(); code != exit.Done || !j.has(".gragas/lock.json") {
				t.Fatalf("init ends %d, want the lock made\n%s", code, j.told()+sayOf(j))
			}
			if !strings.Contains(j.file(pinPath), "part:gone") {
				t.Errorf("the pin is now\n%s", j.file(pinPath))
			}
			j.p.Args = []string{"check"}
			if code := j.run(); code != exit.NotReady || !strings.Contains(j.told()+sayOf(j), "check project: not ready: "+pinPath+" names gone") {
				t.Errorf("check ends %d, and does not read the project\n%s", code, j.told()+sayOf(j))
			}
		})
	}
}
