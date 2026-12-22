package assets_test

import (
	"os"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/host/assets"
)

// TestACopyIsMarkedByItsManifest: the placeholder, and a folder of files with
// no manifest, are no marked copy.
func TestACopyIsMarkedByItsManifest(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		built fstest.MapFS
		want  string
	}{
		{fstest.MapFS{".gitkeep": {}}, assets.Placeholder},
		{fstest.MapFS{"element/index.js": {}}, assets.Placeholder},
		{fstest.MapFS{"element/index.js": {}, "manifest.json": {}}, assets.Marked},
	} {
		a := assets.NewFrom(fstest.MapFS{}, os.DirFS("explorer-placeholder"), c.built)
		if got := assets.Explorer(a); got != c.want {
			t.Errorf("%v is %q, want %q", c.built, got, c.want)
		}
	}
}
