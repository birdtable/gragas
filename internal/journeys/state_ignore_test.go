package journeys

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAPlainGitAddAfterInitDoesNotTakeTheStateFile: after init has set a
// project up, git add of everything takes the .gitignore gragas wrote and not
// this machine's state file, nor a recorded run.
// Risk: a .gitignore that says something git reads otherwise, and a state file
// or a run committed for every other machine to read.
// Cheaper: the unit test holds the bytes; only git says what they mean to it.
func TestAPlainGitAddAfterInitDoesNotTakeTheStateFile(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")
	dir := newFolder(t)
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	ends(t, "init --apply", run(t, dir, env, append(source.initArgs(built), "--apply")...), 0, "done")
	read(t, dir, ".gragas/state.json")
	recordedRun(t, dir)

	gitIn(t, dir, env, "add", "-A")
	staged := strings.Fields(gitIn(t, dir, env, "ls-files", "--", ".gragas"))
	if !slices.Contains(staged, ".gragas/.gitignore") || !slices.Contains(staged, ".gragas/pin.json") ||
		slices.Contains(staged, ".gragas/state.json") || slices.Contains(staged, ".gragas/runs/first/run.json") {
		t.Errorf("git add -A took %v; want the .gitignore and the pin, and no state file and no run", staged)
	}
}

// recordedRun puts one file of a recorded run into the project at dir.
func recordedRun(t *testing.T, dir string) {
	t.Helper()
	run := filepath.Join(dir, ".gragas", "runs", "first")
	if err := os.MkdirAll(run, 0o750); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(run, "run.json"), []byte("{}\n"))
}

// TestInitAsksForTheIgnoreLineWhereGitWouldTakeTheStateFile: over a
// .gitignore of the project's own, init prints the line to add exactly where
// git does not take the file to name the state file, and the same for the
// folder of the recorded runs.
// Risk: an end of a line that init trims and git keeps, or the other way.
// Cheaper: a unit test has no word from git on what a line's end means.
func TestInitAsksForTheIgnoreLineWhereGitWouldTakeTheStateFile(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")

	for _, there := range []string{
		"state.json\n", "state.json  \n", "state.json\r\n", "state.json \r\n",
		"state.json\t\n", "state.json\r \n", "state.json\r\r\n", " state.json\n", "state.json\\ \n",
		"runs/\n", "runs\r\n", "/runs/ \n", "runs/\n!/runs\n", "!runs/\nruns\n", "runs/\t\n",
	} {
		// a project of the row's own: init prints the lines only while it is
		// not set up
		dir := newFolder(t)
		gitIn(t, dir, env, "init", "-q")
		gittest.SetConfig(t, dir, "gc.auto", "0")
		gittest.SetConfig(t, dir, "maintenance.auto", "false")
		if err := os.MkdirAll(filepath.Join(dir, ".gragas"), 0o750); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, filepath.Join(dir, ".gragas", ".gitignore"), []byte(there))
		got := run(t, dir, env, source.initArgs(built)...)
		ends(t, "init, not applied", got, 6, "a line of AGENTS.md")

		filestest.WriteFile(t, filepath.Join(dir, ".gragas", "state.json"), []byte("{}\n"))
		recordedRun(t, dir)
		untracked := strings.Fields(gitIn(t, dir, env, "ls-files", "--others", "--exclude-standard", "--", ".gragas"))
		for file, line := range map[string]string{".gragas/state.json": ".gragas/state.json", ".gragas/runs/first/run.json": ".gragas/runs/"} {
			takes := slices.Contains(untracked, file)
			// the lines stand in a list below the plan, so their indent is its own
			asks := regexp.MustCompile(" " + regexp.QuoteMeta(line) + `\n +goes in a line of \.gitignore`)
			if says := asks.MatchString(got.stdout); says != takes {
				t.Errorf("over %q git takes %s: %v, and init asks for the line: %v\n%s%s", there, file, takes, says, got.stdout, got.stderr)
			}
		}
	}
}
