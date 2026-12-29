package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestALinkedFileOrFolderOfARulebookReadsAlikeOnDiskAndAtACommit: a link to
// nothing is refused by validate, which reads the disk, and by check, which
// reads the commit after the link is gone from the disk, in the same words.
// Planted failure: the disk passes the link over as a file the rulebook does
// not have.
func TestALinkedFileOrFolderOfARulebookReadsAlikeOnDiskAndAtACommit(t *testing.T) {
	t.Parallel()
	for name, says := range map[string]string{"checkers.jsonl": "is a link", "base": "is not a file a rulebook's folder holds there"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, env := gateRepo(t)
			link := filepath.Join(dir, name)
			testenv.Link(t, "nothing", link)
			disk := run(t, dir, env, "validate")
			if said := flat(disk.stdout + disk.stderr); disk.code == 0 || !strings.Contains(said, says) {
				t.Errorf("validate: exit %d, want a refusal saying %q\n%s", disk.code, says, said)
			}
			commitAll(t, dir, env)
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			rev := gateCheck(t, dir, env)
			if said := flat(rev.stdout + rev.stderr); rev.code == 0 || !strings.Contains(said, says) {
				t.Errorf("check: exit %d, want a refusal saying %q\n%s", rev.code, says, said)
			}
		})
	}
}
