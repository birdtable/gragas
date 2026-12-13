package format

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
)

// hashOf is the hash line of a name as the names hasher writes it: the
// SHA-256 of its words folded to lower case and joined by a space.
func hashOf(name string) string {
	sum := digest.Sum([]byte(strings.ToLower(name)))
	return hex.EncodeToString(sum[:])
}

// TestAHashedNameIsFoundAtItsWordCapAndNotOneOver: a hashed name of
// MaxNameWords words is found in a text, and one of MaxNameWords+1 is not,
// since the scan reads runs of at most MaxNameWords words. Planted failure:
// the scan reads one word more or one fewer. boundary: MaxNameWords.
func TestAHashedNameIsFoundAtItsWordCapAndNotOneOver(t *testing.T) {
	t.Parallel()
	words := func(n int) string {
		w := []string{"stand", "in", "made", "up", "of", "words"}
		return strings.Join(w[:n], " ")
	}
	for _, c := range []struct {
		n    int
		want bool
	}{{MaxNameWords, true}, {MaxNameWords + 1, false}} {
		name := words(c.n)
		n, err := ParseNames([]byte("# stand-in names\n" + hashOf(name) + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := n.Find("see " + name + " here"); (got != "") != c.want {
			t.Errorf("a hashed name of %d words (cap %d): Find = %q, found %v want %v", c.n, MaxNameWords, got, got != "", c.want)
		}
	}
}
