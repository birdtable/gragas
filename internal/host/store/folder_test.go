package store_test

import (
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/host/store"
)

// TestTheCopyFolderCleansTheFoldersKeptApart: the folders kept apart come as
// roots are spelt, not as the walk takes them: an uncleaned one refuses no
// folder outside it, and still holds one inside it out. Risk: on Windows no
// speed copy is ever kept by a moved cache.
func TestTheCopyFolderCleansTheFoldersKeptApart(t *testing.T) {
	t.Parallel()
	carried := testenv.TempDir(t)
	apart := []string{carried + "/."}
	if err := store.CopyFolder(filepath.Join(testenv.TempDir(t), "copies"), nil, apart); err != nil {
		t.Errorf("a folder outside: %v", err)
	}
	if err := store.CopyFolder(filepath.Join(carried, "copies"), nil, apart); err == nil {
		t.Error("a folder inside one kept apart is made")
	}
}
