package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
)

// TestTheCommitLineNamesNoRemovedFile: the git part of the pre-commit line that
// init prints, run in a commit that changes one file and removes another, names
// the changed file alone, so a commit that removes a file gives no rules for
// it. Risk: a removed file is answered as a new one, at every such commit.
func TestTheCommitLineNamesNoRemovedFile(t *testing.T) {
	t.Parallel()
	golden, err := os.ReadFile(filepath.FromSlash("../cli/root/testdata/init-wiring.golden"))
	if err != nil {
		t.Fatal(err)
	}
	_, line, found := strings.Cut(string(golden), "hook pre-commit  git ")
	line, _, piped := strings.Cut(line, " | gragas ")
	if !found || !piped {
		t.Fatalf("no pre-commit line in the golden:\n%s", golden)
	}
	dir, env := testenv.TempDir(t), ruleEnv(t)
	gitIn(t, dir, env, "init", "-q")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	put(t, dir, map[string]string{"kept": "a\n", "gone": "b\n"})
	commitAll(t, dir, env)
	filestest.WriteFile(t, filepath.Join(dir, "kept"), []byte("c\n"))
	gitIn(t, dir, env, "rm", "-q", "gone")
	gitIn(t, dir, env, "add", "kept")
	if got := gitIn(t, dir, env, strings.Fields(line)...); got != "kept\n" {
		t.Errorf("git %s named %q, want kept alone", line, got)
	}
}
