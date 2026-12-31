package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
)

// TestAReleaseOverAParentNotFetchedIsNotReady: a dry run of an overlay's release
// fetches nothing, so it ends not ready where the parent was never fetched, names
// it, and gives the line that fetches it. Risk: the plan is said without the
// parent, and its owner says yes to a release that may be refused.
func TestAReleaseOverAParentNotFetchedIsNotReady(t *testing.T) {
	t.Parallel()
	r := releasingBook(t, "/out/releases", func(map[string]string) {}, "release", "--releases", "/out/releases")
	r.p.Config.CacheDir = "/cache"
	r.sc.out.Seed(config.ReleasesDir(r.p.Config.CacheDir), nil)
	r.sc.out.SeedRelease("https://example.com/fixture-parent.git", "v0.9.0", map[string]string{"rulebook.json": "{}\n"})
	code := r.run()
	said := r.told() + r.out.String()
	if code != exit.NotReady || !strings.Contains(said, "the parent fixture-parent 0.9.0 is not in the releases cache") ||
		!strings.Contains(said, "\n"+coreapi.FetchParentLine+"\n") {
		t.Errorf("exit %d\n%s", code, said)
	}
}
