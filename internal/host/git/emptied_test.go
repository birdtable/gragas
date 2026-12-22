package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAFolderOfTheCacheThatHoldsNothingIsNoRelease: a removal that empties a
// release's folder and cannot remove the folder itself, as one held open on
// Windows, leaves it empty in the cache. It is answered as not fetched, and
// the next Fetch places the release at it again, whole, for a tag of a
// repository and for a versions folder. Planted failure: Fetched or Fetch
// answering for any folder that is there.
func TestAFolderOfTheCacheThatHoldsNothingIsNoRelease(t *testing.T) {
	w := newRemote(t, map[string]string{"a": "a"})
	g := w.adapter(t)
	for _, c := range []struct{ name, from, tag string }{
		{"a tag of a repository", w.src, "v1"},
		{"a release of a versions folder", versions(t, map[string]string{"bundle.json": "{}", "p/x.txt": "x"}), "v1.2.3"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, err := g.Fetch(t.Context(), c.from, c.tag)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			whole, err := g.Sum(t.Context(), root)
			if err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(string(root))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if err := os.RemoveAll(filepath.Join(string(root), e.Name())); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := g.Fetched(t.Context(), c.from, c.tag); !errors.Is(err, port.ErrNotFetched) || got != model.Root("") {
				t.Errorf("Fetched of an empty folder = %q, %v; want port.ErrNotFetched and no root", got, err)
			}
			again, err := g.Fetch(t.Context(), c.from, c.tag)
			if err != nil || again != root {
				t.Fatalf("Fetch over an empty folder = %q, %v; want %q", again, err, root)
			}
			if sum, err := g.Sum(t.Context(), again); err != nil || sum != whole {
				t.Errorf("the folder fetched again has the fingerprint %s, %v; want the release's, %s", sum, err, whole)
			}
		})
	}
}
