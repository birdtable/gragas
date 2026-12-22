package coreapi_test

import (
	"path"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAClearSweepsTheKeptFilesItCannotTrust: a file of the explain index or
// the config cache that the owned read cannot read whole is counted by the
// plan and removed by the sweep, its digest with it; a machine with no cache
// folder has none.
func TestAClearSweepsTheKeptFilesItCannotTrust(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	d := strings.Repeat("0a", 32)
	root := w.Seed("/kept", map[string]string{"cache/explain/" + d: "not whole", "cache/config/" + d: "x", "cache/journal/a": "kept"})
	kept := coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d }, Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	w.Instant(time.Unix(1_800_000_000, 0))
	p := w.Ports()
	if err := p.Seals.Seal("explain/"+d, model.Digest("sha256:"+d)); err != nil {
		t.Fatal(err)
	}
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
	if left := w.SealedNames(); len(left) != 0 {
		t.Errorf("the digests of %v are left", left)
	}
	if _, ok := w.File(root, "cache/journal/a"); !ok {
		t.Errorf("the sweep removed a file of another kind")
	}
	if n, err := coreapi.KeptSweep(p, coreapi.Kept{}, 3600); err != nil || n != 0 {
		t.Errorf("KeptSweep with no cache folder = %d, %v; want 0", n, err)
	}
}
