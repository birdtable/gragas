package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestFetchOfAFirstPinReadsWhatTheTagStates: over a pin with a version and no
// content_hash, fetch holds the release to what its tag's message states: the
// rulebook, the version and the fingerprint. One that differs is refused, with
// the files' own fingerprint too, and so is a fingerprint stated twice, in no
// form, or below a first line that is not a release's; each with a step that
// writes no hash, and no copy is kept. A tag that states the files' own
// fingerprint answers the hash to write, held to the tag. One that states none
// answers it held to nothing: a lightweight tag, a message that is not a
// release's, the older form "rulebook v1.4.1" among them, a release's with no
// fingerprint line, and a versions folder.
func TestFetchOfAFirstPinReadsWhatTheTagStates(t *testing.T) {
	t.Parallel()
	sum := porttest.TreeSum(bookFiles())
	other := "t2:" + strings.Repeat("a", 64)
	tagged := func(message string) func(*porttest.World) {
		return func(w *porttest.World) {
			w.SeedRelease(bookFrom, "v1.0.0", bookFiles())
			w.SeedTag(bookFrom, "v1.0.0", strings.Repeat("1", 40), message)
		}
	}
	right := porttest.TagMessage("book", "1.0.0", sum)
	const sameSum = "the files' own fingerprint"
	for name, c := range map[string]struct {
		seed    func(*porttest.World)
		refused []string // what the refusal names; none for a hash answered
	}{
		sameSum:                   {seed: tagged(right)},
		"another fingerprint":     {tagged(porttest.TagMessage("book", "1.0.0", other)), []string{sum, other}},
		"stated twice":            {tagged(right + "fingerprint: " + sum + "\n"), []string{sum, "twice"}},
		"in no form":              {tagged(porttest.TagMessage("book", "1.0.0", "t2:short")), []string{sum, "t2:short"}},
		"no space before it":      {tagged("release book 1.0.0\n\nfingerprint:" + other + "\n"), []string{sum, "fingerprint:" + other}},
		"a v in the first line":   {tagged("release book v1.0.0\n\nfingerprint: " + other + "\n"), []string{sum, "release book v1.0.0"}},
		"a version alone":         {tagged("v1.0.0\n\nfingerprint: " + sum + "\n"), []string{sum, "v1.0.0"}},
		"another rulebook":        {tagged(porttest.TagMessage("other", "1.0.0", sum)), []string{sum, `a release of "other"`, `names "book"`}},
		"an older release's tag":  {tagged(porttest.TagMessage("book", "0.9.0", sum)), []string{sum, "release 0.9.0", "names 1.0.0"}},
		"another, no fingerprint": {tagged("release book 0.9.0\n"), []string{sum, "release 0.9.0"}},
		"a lightweight tag":       {seed: func(w *porttest.World) { w.SeedRelease(bookFrom, "v1.0.0", bookFiles()) }},
		"not a release's message": {seed: tagged("a first release\n\nfor everybody\n")},
		"the older form":          {seed: tagged("rulebook v1.4.1\n")},
		"no fingerprint line":     {seed: tagged("release book 1.0.0\n")},
		"a versions folder":       {seed: func(w *porttest.World) { w.SeedFolderRelease(bookFrom, "v1.0.0", bookFiles()) }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			c.seed(w)
			w.CommitTip(bookFrom, "README.md", "a rulebook\n")
			w.Seed(fetchRepo, map[string]string{
				".git":  "gitdir: elsewhere\n",
				pinFile: `{"format":1,"rulebook":"book","source":"` + bookFrom + `","tags":["part:base"],"version":"1.0.0"}` + "\n",
			})
			got, err := fetchOn(t, w, "2026-11-22")
			if _, held := w.Ports().Medium.Held(t.Context(), bookFrom, "1.0.0"); !errors.Is(held, port.ErrNotFetched) {
				t.Errorf("Held = %v, want no copy kept", held)
			}
			if c.refused == nil {
				held := model.FetchHeldToNothing
				if name == sameSum {
					held = model.FetchHeldToTag
				}
				if err != nil || got.State != model.FetchFirst || got.Sum != sum || got.HeldTo != held {
					t.Errorf("FetchAt = %+v, %v, want the hash %s to write, held to %q", got, err, sum, held)
				}
				return
			}
			refusal, ok := coreapi.AsRefusal(err)
			if !ok || refusal.Word() != model.Refused {
				t.Fatalf("FetchAt = %+v, %v, want it refused", got, err)
			}
			for _, s := range c.refused {
				if !strings.Contains(refusal.Observed(), s) {
					t.Errorf("Observed() = %q, want it to name %q", refusal.Observed(), s)
				}
			}
			if !strings.Contains(refusal.Hint(), "publisher") || !strings.Contains(refusal.Hint(), "take it into no project") || got.Sum != "" {
				t.Errorf("Hint() = %q, Sum = %q, want the publisher asked and no hash to write", refusal.Hint(), got.Sum)
			}
		})
	}
}
