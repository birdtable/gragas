package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// renamedRelease is tree with the rulebook's own name changed to other-book.
func renamedRelease(t *testing.T, tree map[string]string) map[string]string {
	t.Helper()
	out := maps.Clone(tree)
	for path, data := range out {
		if strings.HasSuffix(path, "rulebook.json") {
			out[path] = strings.ReplaceAll(data, `"fixture-parent"`, `"other-book"`)
		}
	}
	if maps.Equal(out, tree) {
		t.Fatal("the release names no rulebook to change")
	}
	return out
}

// TestInitRefusesANameTheReleaseDoesNotHave: the name asked for is the
// release's own, whatever its tag says. Risk: a pin that names one rulebook
// and follows another.
func TestInitRefusesANameTheReleaseDoesNotHave(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorldOf(t, renamedRelease(t, placingRelease(t)), "")
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	const want = "release 0.9.0 of fixture-parent is the rulebook other-book"
	if ok || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), want) {
		t.Errorf("preview %v %+v, want %q", ok, out.Refusal, want)
	}
}

// TestUpgradeRefusesANameTheReleaseDoesNotHave: the same at an upgrade's
// target.
func TestUpgradeRefusesANameTheReleaseDoesNotHave(t *testing.T) {
	t.Parallel()
	tree := renamedRelease(t, upRelease(t, "1.2.0"))
	_, _, r, err := upgraded(t, upProject{
		lists: []string{"1.0.0", "1.2.0"}, git: true, pin: "1.0.0", lock: "1.0.0", hash: porttest.TreeSum(tree),
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedRelease(upFrom, "v1.2.0", tree)
			w.SeedTag(upFrom, "v1.2.0", strings.Repeat("ab", 20), "release fixture-parent 1.2.0\n")
		},
	})
	const want = "release 1.2.0 of fixture-parent is the rulebook other-book"
	if err != nil || r == nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), want) {
		t.Errorf("got %+v, %v, want %q", r, err, want)
	}
}
