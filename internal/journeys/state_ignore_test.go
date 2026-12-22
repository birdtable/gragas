package journeys

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// TestAPlainGitAddAfterInitDoesNotTakeTheStateFile: after init has set a
// project up, git add of everything takes the .gitignore gragas wrote and not
// this machine's state file.
// Risk: a .gitignore that says something git reads otherwise, and a state file
// committed for every other machine to read.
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

	gitIn(t, dir, env, "add", "-A")
	staged := strings.Fields(gitIn(t, dir, env, "ls-files", "--", ".gragas"))
	if !slices.Contains(staged, ".gragas/.gitignore") || !slices.Contains(staged, ".gragas/pin.json") || slices.Contains(staged, ".gragas/state.json") {
		t.Errorf("git add -A took %v; want the .gitignore and the pin, and no state file", staged)
	}
}
