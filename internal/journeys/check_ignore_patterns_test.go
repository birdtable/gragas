package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
)

// prettierRepo is a project that pins a book with a rule that binds Prettier,
// committed once and branched as gateBase. Its two ignore files each name a
// tracked file in another case. Where fold is true, the clone's own config says
// core.ignorecase=true.
func prettierRepo(t *testing.T, fold bool) (dir string, env map[string]string) {
	t.Helper()
	book := projectBook()
	book[rulesFile] += `{"id":"go.errors.2","statement":"Format with Prettier.","strength":"must","status":"active","origin":"authored","tags":["go","go.errors"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"prettier","target":"config","entry":"semi","severity":"error","rung":0,"run_point":"push"}]}` + "\n"
	book["tools.jsonl"] = toolRows("prettier", "task")
	dir = projectRepoOf(t, book, bookPin, "gate")
	if err := os.Remove(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		".gitignore": "NOTES.md\n", ".prettierignore": "Draft.md\n",
		"notes.md": "notes\n", "draft.md": "draft\n", "extra.md": "extra\n",
	} {
		filestest.WriteFile(t, filepath.Join(dir, name), []byte(body))
	}
	env = ruleEnv(t)
	env["GRAGAS_BASE_REF"] = gateBase
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	if fold {
		gittest.SetConfig(t, dir, "core.ignorecase", "true")
	}
	gitIn(t, dir, env, "add", "-f", "notes.md", "draft.md")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	return dir, env
}

// ignoreSaid is what check printed in the project, its wrapped lines joined.
// It fails the test where check did not come as far as the Prettier rule.
func ignoreSaid(t *testing.T, dir string, env map[string]string) string {
	t.Helper()
	got := gateCheck(t, dir, env)
	said := strings.Join(strings.Fields(got.stdout+got.stderr), " ")
	if !strings.Contains(said, "prettier: 1 binding not judged") {
		t.Fatalf("check did not reach the Prettier rule: exit %d\n%s%s", got.code, got.stdout, got.stderr)
	}
	return said
}

// unchangedNotesNothing commits one file past the merge base, no ignore file.
func unchangedNotesNothing(t *testing.T, fold bool) {
	t.Helper()
	dir, env := prettierRepo(t, fold)
	filestest.WriteFile(t, filepath.Join(dir, "later.md"), []byte("later\n"))
	commitAll(t, dir, env)
	said := ignoreSaid(t, dir, env)
	for _, no := range []string{"leaves out is not known", "now left out"} {
		if strings.Contains(said, no) {
			t.Errorf("unchanged ignore files: check says %q\n%s", no, said)
		}
	}
}

// newLineIsNoted commits one new line that leaves out a tracked file.
func newLineIsNoted(t *testing.T, fold bool) {
	t.Helper()
	dir, env := prettierRepo(t, fold)
	edit(t, dir, ".prettierignore", "Draft.md\n", "Draft.md\nextra.md\n")
	commitAll(t, dir, env)
	said := ignoreSaid(t, dir, env)
	for _, want := range []string{".prettierignore:2", "extra.md", "now left out"} {
		if !strings.Contains(said, want) {
			t.Errorf("a new ignore line: check does not say %q\n%s", want, said)
		}
	}
}

// TestCheckWithUnchangedIgnoreFilesNotesNoFileLeftOut: in a clone whose own
// config says core.ignorecase=true, check notes no file as left out where no
// ignore file changed since the merge base.
// Risk: a pattern read by case at one end alone notes a file nobody left out.
// Cheaper: a unit test's stand-in for git is no git with that config.
func TestCheckWithUnchangedIgnoreFilesNotesNoFileLeftOut(t *testing.T) {
	t.Parallel()
	unchangedNotesNothing(t, true)
}

// TestCheckWithUnchangedIgnoreFilesInACaseExactClone: the same in a clone that
// matches by exact case.
// Risk: the question by exact case fails in the built program on any clone.
// Cheaper: a unit test's stand-in for git runs no git.
func TestCheckWithUnchangedIgnoreFilesInACaseExactClone(t *testing.T) {
	t.Parallel()
	unchangedNotesNothing(t, false)
}

// TestCheckNotesAFileANewIgnoreLineLeavesOut: in a clone that ignores case, one
// new line that leaves out a tracked file is a finding at that ignore file.
// Risk: the rule for unchanged ignore files passes a changed one too.
// Cheaper: a unit test's stand-in for git is no git with that config.
func TestCheckNotesAFileANewIgnoreLineLeavesOut(t *testing.T) {
	t.Parallel()
	newLineIsNoted(t, true)
}

// TestCheckNotesANewIgnoreLineInACaseExactClone: the same in a clone that
// matches by exact case.
// Risk: a new line is passed, or not read, in an ordinary clone.
// Cheaper: a unit test's stand-in for git runs no git.
func TestCheckNotesANewIgnoreLineInACaseExactClone(t *testing.T) {
	t.Parallel()
	newLineIsNoted(t, false)
}

// TestCheckNamesATempFolderItCannotMatchIn: with a temp folder whose path holds
// the character that parts a list of paths, check says to set another one and
// not to mend the ignore file; with a plain temp folder the same project has no
// such finding. That character is ':' but on Windows, and the database opens no
// file below such a path, so there check ends not ready at the load.
// Risk: the person is sent to an ignore file that is not at fault.
// Cheaper: a unit test's stand-in for git makes no work folder.
func TestCheckNamesATempFolderItCannotMatchIn(t *testing.T) {
	t.Parallel()
	dir, env := prettierRepo(t, false)
	filestest.WriteFile(t, filepath.Join(dir, "later.md"), []byte("later\n"))
	commitAll(t, dir, env)
	top := filestest.Private(t)
	envWith := func(name string) map[string]string {
		temp := filepath.Join(top, name)
		if err := os.Mkdir(temp, 0o700); err != nil {
			t.Fatal(err)
		}
		vars, err := proc.TempEnv(temp)
		if err != nil {
			t.Fatal(err)
		}
		for _, kv := range vars {
			k, v, _ := strings.Cut(kv, "=")
			env[k] = v
		}
		return env
	}
	const unknown, notAtFault = "leaves out is not known", "of the ignore file apart"
	wants := []string{"the path of the temp folder holds", "set the temp folder"}
	var parted string
	if parts := envWith("a" + string(os.PathListSeparator) + "b"); os.PathListSeparator == ';' { // Windows: the database takes that character
		parted, wants = ignoreSaid(t, dir, parts), append(wants, unknown)
	} else {
		got := gateCheck(t, dir, parts)
		parted = strings.Join(strings.Fields(got.stdout+got.stderr), " ")
		if got.code != 4 {
			t.Errorf("a temp folder that parts a list: exit %d, want not ready (4)\n%s", got.code, parted)
		}
	}
	for _, want := range wants {
		if !strings.Contains(parted, want) {
			t.Errorf("a temp folder that parts a list: check does not say %q\n%s", want, parted)
		}
	}
	if strings.Contains(parted, notAtFault) {
		t.Errorf("a temp folder that parts a list: check says %q\n%s", notAtFault, parted)
	}
	if plain := ignoreSaid(t, dir, envWith("ab")); strings.Contains(plain, unknown) {
		t.Errorf("the same project, a plain temp folder: check says %q\n%s", unknown, plain)
	}
}
