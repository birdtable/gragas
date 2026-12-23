package pathglob_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/bmatcuk/doublestar/v4"
)

// TestEndingStarPartsAreMatchedAsOne: a glob that ends in many /** parts is
// tried as often as one that ends in one, and answers the same. Risk: a glob is
// tried once for each of its ending parts.
func TestEndingStarPartsAreMatchedAsOne(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		head, path string
		want       bool
	}{
		{"x/y", "z", false},
		{"x/y", "x/y", true},
		{"x/y", "x/y/a/b", true},
		{"x/**/q", "x/a/b", false},
		{"**", "a/b", true},
	} {
		tries := 0
		got := pathglob.MatchBy(c.head+strings.Repeat("/**", 1000), c.path, func(pattern, name string) (bool, error) {
			tries++
			return doublestar.Match(pattern, name)
		})
		if got != c.want || tries > 2 {
			t.Errorf("%s and /** parts against %s = %v in %d tries, want %v in 2 at most", c.head, c.path, got, tries, c.want)
		}
	}
}
