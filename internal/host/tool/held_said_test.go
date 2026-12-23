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
	if got := tool.ChildLine(nil, []byte(whole)); got != "'"+whole+"'" {
		t.Errorf("at the limit: %q", got)
	}
	pad := strings.Repeat("a", 395)
	if got, want := tool.ChildLine(nil, []byte("first\n"+pad+" zorbquux here")), "'"+pad+"…'"; got != want {
		t.Errorf("a name across the limit: %q, want %q", got, want)
	}
}

// TestAHeldChildsLineHidesAListedName: the line is said with a listed name
// hidden before it is cut, and no word of it is shown where the names list
// cannot be read.
// Risk: a listed name is shown in part.
func TestAHeldChildsLineHidesAListedName(t *testing.T) {
	t.Parallel()
	hide := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	pad := strings.Repeat("a", 392)
	if got, want := tool.ChildLine(hide, []byte("first\n"+pad+" zorb quux")), "'"+pad+" <name>'"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	unread := func(string) string { return "(not shown: the names list cannot be read)" }
	if got, want := tool.ChildLine(unread, []byte("first\n"+pad+" zorb quux")), "'(not shown: the names list cannot be read)'"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
