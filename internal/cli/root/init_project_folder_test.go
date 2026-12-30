package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitInAFolderWithoutPartsNamesTheRoot: in a folder below its
// repository's root no part can be proposed, and --tags alone does not serve a
// tool that needs a line. Risk: init sends somebody new to --tags and no
// further.
func TestInitInAFolderWithoutPartsNamesTheRoot(t *testing.T) {
	t.Parallel()
	const says, next = "is not served yet where a tool needs a line in its config", "set gragas up at the repository's root: run gragas init at the repository's root"
	for name, c := range map[string]struct {
		dir    string
		parts  []string
		word   model.Word
		code   int
		folder bool
	}{
		"in a folder":             {dir: "/w/repo/svc", word: model.NotReady, code: exit.NotReady, folder: true},
		"at the root":             {dir: "/w/repo", word: model.Usage, code: exit.Usage},
		"in a folder, with parts": {dir: "/w/repo/svc", parts: []string{"--tags", "part:base"}, word: model.Done, code: exit.Done},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--apply"}, c.parts...)
			j, _ := releasedInit(t, nil, args...)
			root := j.sc.out.Seed("/w/repo", map[string]string{".git": gitFile})
			if c.dir != "/w/repo" {
				root = j.sc.out.Seed(c.dir, nil)
			}
			j.sc.out.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
			j.p.World.Tree = inFolder{j.p.World.Tree, c.dir}
			code := j.run()
			said := j.told() + sayOf(j)
			_, pinned := j.sc.out.File(root, pinPath)
			if code != c.code || j.sc.closing() != c.word || pinned != (c.word == model.Done) {
				t.Fatalf("exit %d, word %q, pin written %v; want %d, %q\n%s", code, j.sc.closing(), pinned, c.code, c.word, said)
			}
			if got := strings.Contains(said, says) && strings.Contains(said, next); got != c.folder {
				t.Errorf("the folder's sentences said: %v, want %v\n%s", got, c.folder, said)
			}
		})
	}
}

// TestInitInAFolderWithNoPartsSaysWhyTheReleaseWasNotRead: the folder's
// sentence does not hide that the release could not be read. Risk: a wrong
// --version reads as a folder that is not served.
func TestInitInAFolderWithNoPartsSaysWhyTheReleaseWasNotRead(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "9.9.9")
	j.sc.out.Seed("/w/repo", map[string]string{".git": gitFile})
	root := j.sc.out.Seed("/w/repo/svc", nil)
	j.sc.out.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
	j.p.World.Tree = inFolder{j.p.World.Tree, "/w/repo/svc"}
	code := j.run()
	said := j.told() + sayOf(j)
	if code != exit.Usage || strings.Contains(said, "is not served yet") || !strings.Contains(said, "9.9.9") {
		t.Errorf("exit %d, want the reason release 9.9.9 was not read and nothing of the folder\n%s", code, said)
	}
}
