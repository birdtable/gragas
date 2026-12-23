package proof_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAMessageHoldsNoPartOfACutWord: a text too long for its message ends
// between two words, and a name or a sum that fits is said whole.
//
// Risk: a message holds a part of a word that was cut, or no name at all.
func TestAMessageHoldsNoPartOfACutWord(t *testing.T) {
	t.Parallel()
	first := strings.Repeat("x", 74)
	if got, want := proof.Clip(first+" "+strings.Repeat("é", 20)), first+"..."; got != want {
		t.Errorf("Clip = %q, want %q", got, want)
	}
	for name, word := range map[string]string{
		"a long name of a rule": "declaration-block-no-duplicate-properties",
		"a sum":                 "sha256:" + strings.Repeat("a1", 32),
		"a word at the limit":   strings.Repeat("x", 80),
	} {
		if got := proof.Clip(word); got != word {
			t.Errorf("%s: Clip = %q, want it whole", name, got)
		}
	}
	if got := proof.Clip(strings.Repeat("x", 81)); got != "..." {
		t.Errorf("a word over the limit: Clip = %q, want the mark alone", got)
	}
}

// TestAReasonWithBadBytesIsCutAtItsLimit: a byte that is no UTF-8 counts as
// one character of a plugin's reason.
//
// Risk: a message says a whole reason of any length and that it is cut.
func TestAReasonWithBadBytesIsCutAtItsLimit(t *testing.T) {
	t.Parallel()
	why := strings.Repeat("\xff ", 300)
	want := plugin.Shown(strings.Repeat("\xff ", 199)+"\xff") + "... (cut at 400 characters)"
	if got := proof.Quoted(why); got != want {
		t.Errorf("Quoted = %d bytes, want %d", len(got), len(want))
	}
}

// A listed name that stands across a cut is hidden whole: the words are said
// first and cut after. The made-up name has two words, since a cut keeps
// whole words and would drop a name of one word in either order. With a names
// list that cannot be read no word of either is shown.
func TestANameAcrossACutIsHiddenWhole(t *testing.T) {
	t.Parallel()
	say := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "[hidden]") }
	for name, got := range map[string]string{
		"a word of the book":    proof.ClipSaid(say, strings.Repeat("a", 73)+" zorb quux"),
		"what a plugin answers": proof.QuotedSaid(say, strings.Repeat("a", 393)+" zorb quux"),
	} {
		if strings.Contains(got, "zorb") {
			t.Errorf("%s: a part of the name is shown: %q", name, got)
		}
	}
	const unread = "(not shown: the names list cannot be read)"
	none := func(string) string { return unread }
	for name, got := range map[string]string{
		"a word of the book":    proof.ClipSaid(none, strings.Repeat("a", 73)+" zorb quux"),
		"what a plugin answers": proof.QuotedSaid(none, strings.Repeat("a", 393)+" zorb quux"),
	} {
		if !strings.HasPrefix(got, "(not shown") && !strings.HasPrefix(got, "\"(not shown") || strings.Contains(got, "zorb") {
			t.Errorf("%s, a list not read: %q", name, got)
		}
	}
}
