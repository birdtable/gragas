package tool_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/tool"
)

// TestALongLineOfAHeldChildEndsBetweenTwoWords: the last line of a held child
// is quoted whole up to 400 bytes, and a longer one is cut between two words.
//
// Risk: a message holds a part of a word that was cut.
func TestALongLineOfAHeldChildEndsBetweenTwoWords(t *testing.T) {
	t.Parallel()
	whole := strings.Repeat("a", 391) + " zorbquux"
	if got := tool.ChildLine([]byte(whole)); got != "'"+whole+"'" {
		t.Errorf("at the limit: %q", got)
	}
	pad := strings.Repeat("a", 395)
	if got, want := tool.ChildLine([]byte("first\n"+pad+" zorbquux here")), "'"+pad+"…'"; got != want {
		t.Errorf("a name across the limit: %q, want %q", got, want)
	}
}
