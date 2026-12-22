package gatetest

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/dev/pinned"
)

// TestOfIsThePinnedReleaseAndShippedTheRepositorysPresets: Of reads the rulebook from the
// release .gragas/pin.json names, below the clone's releases folder (pinned.Folder), and Shipped reads the
// generated lines of the repository's own presets, not the release's. Risk: the gate's tests
// reading a rulebook other than the pinned one, or counting as held what the release ships
// and gragas does not.
func TestOfIsThePinnedReleaseAndShippedTheRepositorysPresets(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..")
	book := Of(t, root, configtest.Inherited())
	rels, err := pinned.Folder(root, configtest.Inherited())
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(rels, book.Dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("Of's Dir %s is not below %s", book.Dir, rels)
	}
	held, name := book.Rulebook, "rulebook.yaml"
	if book.Bundled {
		held, name = os.DirFS(book.Dir), pinned.BundleFile
	}
	if _, err := fs.Stat(held, name); err != nil {
		t.Fatalf("the pinned book holds no %s: %v", name, err)
	}
	if book.Root != root {
		t.Errorf("Of's Root is %s, want %s", book.Root, root)
	}
	if got := book.Shipped(t); len(got) < 20 {
		t.Errorf("the repository's presets ship %d rules, fewer than gragas holds", len(got))
	}
}
