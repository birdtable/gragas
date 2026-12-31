package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	testenv "github.com/birdtable/go-testkit"
)

// TestAnExemptionsExitLearnsNothingOfAFileOutsideTheProject: an exit names a
// file whose existence check reports, so an exit through a link to a file
// outside the project would tell the project that existence on the machine
// that runs check. The project check reads the project through its root, so
// it says the same whether the file outside is there or not, and names the
// exit as a file that does not exist. That a project with no exemptions file
// has none is core's (TestExemptionsNoFileMeansNothingExempt). Risk: a
// committed link that reads the machine of whoever runs check.
func TestAnExemptionsExitLearnsNothingOfAFileOutsideTheProject(t *testing.T) {
	t.Parallel()
	dir, env := repoProject(t)
	outside := filepath.Join(testenv.TempDir(t), "outside.md")
	put(t, dir, map[string]string{"gate/exemptions.json": `{"exemptions": [{"id": "linked", "rule": "go.errors.1", "path": ".", "reason": "the list is the owner's", "exit": "linked.md", "owner": "gate", "expires": "2999-12-31"}]}` + "\n"})
	testenv.Link(t, outside, filepath.Join(dir, "linked.md"))
	filestest.WriteFile(t, outside, []byte("a page\n"))
	there := run(t, dir, env, "check")
	if err := os.Remove(outside); err != nil {
		t.Fatal(err)
	}
	gone := run(t, dir, env, "check")
	said := flat(there.stdout)
	if there.code != gone.code || scrub(there.stdout+there.stderr, "") != scrub(gone.stdout+gone.stderr, "") || !strings.Contains(said, "its exit linked.md is a file that does not exist") {
		t.Errorf("exit %d and %d; check says one thing with the file outside there:\n%s%s\nand another without it:\n%s%s", there.code, gone.code, there.stdout, there.stderr, gone.stdout, gone.stderr)
	}
}
