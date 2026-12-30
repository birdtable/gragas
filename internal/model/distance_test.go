package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnEditDistanceCountsCharacters: the distance behind "did you mean" counts
// a character that is several bytes as one. Risk: a name one letter off is
// offered or not by how the letter is encoded. Planted: bytes counted.
func TestAnEditDistanceCountsCharacters(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		claim, a, b string
		want        int
	}{
		{"two empty texts are the same", "", "", 0},
		{"each character added counts", "", "ab", 2},
		{"a character changed counts one", "gen", "gem", 1},
		{"changes and additions add up", "kitten", "sitting", 3},
		{"an accented letter is one character", "cafe", "café", 1},
		{"an accented letter first in a name too", "né", "ne", 1},
	} {
		if got := model.EditDistance(c.a, c.b); got != c.want {
			t.Errorf("%s: EditDistance(%q, %q) = %d, want %d", c.claim, c.a, c.b, got, c.want)
		}
	}
}

// TestTheNewestIsAReleaseVersion: the highest is taken by number, and a text
// that is no release version, a zero before a digit among them, is never named.
// Risk: a tag no release has is chosen as the newest.
func TestTheNewestIsAReleaseVersion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		versions []string
		want     string
	}{
		{[]string{"1.9.0", "1.10.0", "1.2.3"}, "1.10.0"},
		{[]string{"0.0.0"}, "0.0.0"},
		{[]string{"1.0.0", "02.0.0", "3.0.0-rc.1", "v4.0.0", "5.0"}, "1.0.0"},
		{nil, ""},
	} {
		if got := model.Newest(c.versions); got != c.want {
			t.Errorf("Newest(%q) = %q, want %q", c.versions, got, c.want)
		}
	}
}
