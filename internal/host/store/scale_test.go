package store

import (
	"math"
	"slices"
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
		"files": New(scaletest.TableFiles(), nil),
		"copy":  WithCache(scaletest.TableFiles(), cacheOf(t, 1, &builds)),
	} {
		rb, err := b.Load(t.Context(), s)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Cleanup(func() { _ = rb.Close() })
		// The generated file's exemption is by a glob of files, which goes by the
		// package's folder and so lifts nothing: it has the first area's rules
		// in force but the first. No file has the rule that is exempt in the
		// whole package.
		for path, want := range map[string]int{b.Written(): b.Applying(), b.Generated(): b.ApplyingGenerated(), "src/none.ts": 0} {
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

// TestAWordSearchFindsTheFiveBestRulesFromTheFilesAndFromTheCopy: the word
// table is filled on every load, from a rule's name, what it says and the terms
// of its tags, and a search folds its text as the table does.
// Risk: a small rulebook, which has no copy, finds nothing, or a rule is found
// by one way of writing a word and not by another.
func TestAWordSearchFindsTheFiveBestRulesFromTheFilesAndFromTheCopy(t *testing.T) {
	t.Parallel()
	b, err := scaletest.Rules(45)
	if err != nil {
		t.Fatal(err)
	}
	// A rule of an area has 21 words with its tag's term, two of them twice,
	// and the one rule that names a library has 11: 956 words in 46 rules.
	// Its score is of a word it has once and holding rules have.
	score := func(length, holding float64) float64 {
		return math.Log(1+(46-holding+0.5)/(holding+0.5)) * 2.2 / (1 + 1.2*(0.25+0.75*length*46/956))
	}
	last := map[string]float64{"library": score(11, 1), "tsx": score(21, 46)}
	var builds atomic.Int32
	for name, s := range map[string]port.Store{
		"files": New(scaletest.TableFiles(), nil, scaletest.Fill()...),
		"copy":  WithCache(scaletest.TableFiles(), cacheOf(t, 1, &builds), scaletest.Fill()...),
	} {
		rb, err := b.Load(t.Context(), s)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Cleanup(func() { _ = rb.Close() })
		for text, want := range map[string][]string{
			"library":                    {"package.exempt.1"},
			"LIBRARY, library: (names)!": {"package.exempt.1"},
			"rule 37":                    {"areab.rule.37", "areaa.rule.1", "areaa.rule.10", "areaa.rule.11", "areaa.rule.12"},
			"tsx":                        {"package.exempt.1", "areaa.rule.1", "areaa.rule.10", "areaa.rule.11", "areaa.rule.12"},
			"'; DROP TABLE words; --":    nil,
			"?!":                         nil,
		} {
			found, err := scaletest.Search(t.Context(), rb, text)
			var got []string
			for _, m := range found {
				got = append(got, m.Item)
			}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%s: a search for %q found %v, %v; want %v", name, text, got, err, want)
			}
			if want, ok := last[text]; ok && len(found) > 0 && math.Abs(found[len(found)-1].Score-want) > 1e-9 {
				t.Errorf("%s: the last score for %q is %v, want %v", name, text, found[len(found)-1].Score, want)
			}
		}
		if found, err := scaletest.Search(t.Context(), rb, ""); err != nil || len(found) != 0 {
			t.Errorf("%s: a search for no text found %v, %v; want nothing", name, found, err)
		}
	}
	if builds.Load() != 1 {
		t.Errorf("%d copies were built, want 1", builds.Load())
	}
}
