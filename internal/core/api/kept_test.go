package coreapi_test

import (
	"path"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAClearSweepsTheKeptFilesItCannotTrust: a file of the explain index or
// the config cache that the owned read cannot read whole is counted by the
// plan and removed by the sweep; a machine with no cache folder has none.
func TestAClearSweepsTheKeptFilesItCannotTrust(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	d := strings.Repeat("0a", 32)
	root := w.Seed("/home", map[string]string{"cache/explain/" + d: "not whole", "cache/config/" + d: "x", "cache/journal/a": "kept"})
	kept := coreapi.Kept{Parent: "/home", Name: "cache", Version: "1.0.0", Rel: config.CachePath, Abs: func(rel string) string { return path.Join("/home/cache", rel) }}
	w.Instant(time.Unix(1_800_000_000, 0))
	p := w.Ports()
	if n, err := coreapi.KeptStale(p, kept, 3600); err != nil || n != 2 {
		t.Fatalf("KeptStale = %d, %v; want 2", n, err)
	}
	if n, err := coreapi.KeptSweep(p, kept, 3600); err != nil || n != 2 {
		t.Fatalf("KeptSweep = %d, %v; want 2", n, err)
	}
	for _, f := range []string{"cache/explain/" + d, "cache/config/" + d} {
		if _, ok := w.File(root, f); ok {
			t.Errorf("%s is left", f)
		}
	}
	if _, ok := w.File(root, "cache/journal/a"); !ok {
		t.Errorf("the sweep removed a file of another kind")
	}
	if n, err := coreapi.KeptSweep(p, coreapi.Kept{}, 3600); err != nil || n != 0 {
		t.Errorf("KeptSweep with no cache folder = %d, %v; want 0", n, err)
	}
}
