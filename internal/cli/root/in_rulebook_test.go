package root

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const pinsNothingHere = "this folder holds a rulebook, and gragas check reads no project's pin here"

// pinsByHand are pins with no lock that upgrade sends to init in a project: of a
// built release, of a tag that holds the rulebook's source, and in YAML, each as
// the file it is.
func pinsByHand(t *testing.T) map[string]map[string]string {
	t.Helper()
	_, hash := releasedInit(t, nil)
	pin := func(sum, version string) string {
		return `{"content_hash":"` + sum + `","format":1,"rulebook":"demo","source":"` + lineFrom + `","tags":["part:gone"],"version":"` + version + `"}` + "\n"
	}
	return map[string]map[string]string{
		"a built release":    {pinPath: pin(hash, "1.0.0")},
		"the rulebook's own": {pinPath: pin(porttest.TreeSum(bookSource()), "0.8.0")},
		"a pin left in YAML": {oldPinPath: oldPinFile},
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
// rulebook.jsonl or a rulebook.yaml of its own, init --kind project and upgrade
// both end not ready, with the same words, over each pin with no lock and over
// none; neither names a line of init, and the pin stays.
// Risk: upgrade names init, and init the folder, for ever; or init writes a pin
// that upgrade follows and check never reads.
func TestNoCommandMakesAProjectOfARulebooksFolder(t *testing.T) {
	t.Parallel()
	for name, pin := range pinsByHand(t) {
		for _, book := range []string{"rulebook.jsonl", "rulebook.yaml"} {
			for _, args := range [][]string{{"init", "--kind", "project"}, {"upgrade"}} {
				t.Run(name+", "+book+", "+args[0], func(t *testing.T) {
					t.Parallel()
					j := inFolderOf(t, pin, book, args...)
					code := j.run()
					if said := j.told() + sayOf(j); code != exit.NotReady || j.sc.closing() != model.NotReady || !strings.Contains(said, pinsNothingHere) || strings.Contains(said, "gragas init") {
						t.Errorf("exit %d, want not ready, saying %q and no line of init\n%s", code, pinsNothingHere, said)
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
	flags := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base"}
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
