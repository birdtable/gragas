package store

import (
	"sync/atomic"
	"testing"

	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/scaletest"
)

// TestAGeneratedBookAnswersWhichRulesApply holds the book the scale tests
// measure to the real store: it loads with every check, from its files and
// through the copy, and a file gets the rules made to apply to it.
func TestAGeneratedBookAnswersWhichRulesApply(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(45)
	if err != nil {
		t.Fatal(err)
	}
	var builds atomic.Int32
	for name, s := range map[string]port.Store{
		"files": New(scaletest.TableFiles()),
		"copy":  WithCache(scaletest.TableFiles(), cacheOf(t, 1, &builds)),
	} {
		rb, err := b.Load(t.Context(), s)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Cleanup(func() { _ = rb.Close() })
		// The generated file is exempt from the first rule of each of the three
		// areas, one of them its own area's, so it has 19 of the 23. No file has
		// the rule that is exempt in the whole package.
		for path, want := range map[string]int{b.Written(): b.Applying(), b.Generated(): 19, "src/none.ts": 0} {
			got, err := scaletest.FileRules(t.Context(), rb, path)
			if err != nil || len(got.Rows) != want {
				t.Errorf("%s: %s has %d rows, %v; want %d", name, path, len(got.Rows), err, want)
			}
		}
	}
	if builds.Load() != 1 {
		t.Errorf("%d copies were built, want 1", builds.Load())
	}
}
