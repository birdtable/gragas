package fs_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/port"
)

// TestALinkMadeBeforeItsFolderThatLeadsOutIsOutside: a link planted before its
// folder is there, which on Windows is a file link to a folder, and which leads
// out of the root, is refused by OpenIn matching ErrOutside.
// Risk: a link out of the project is named as a file that cannot be read, and a
// person looks for a missing right and not at the link.
func TestALinkMadeBeforeItsFolderThatLeadsOutIsOutside(t *testing.T) {
	t.Parallel()
	base := testenv.TempDir(t)
	dir, away := filepath.Join(base, "root"), filepath.Join(base, "away")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, away, filepath.Join(dir, "late"))
	// The link made before its folder is the case under test, which testenv.Link
	// refuses at the test's end where the folder is there: it is gone by then.
	t.Cleanup(func() {
		if err := os.Remove(away); err != nil {
			t.Error(err)
		}
	})
	if err := os.Mkdir(away, 0o750); err != nil {
		t.Fatal(err)
	}
	tr, _, root := opened(t, dir)
	if got, err := tr.OpenIn(root, "late"); !errors.Is(err, port.ErrOutside) {
		t.Errorf("OpenIn(late) = %s, %v, want ErrOutside", got, err)
	}
}
