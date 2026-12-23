package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARefusalAndAReplacedPinAreSaidBeforeTheyAreCut: the words of a fetch's
// refusal and the source of a pin that init replaces are said first and cut
// after, so a name of several words that stands across the cut is found whole.
// Under a list that cannot be read the refusal shows no word of the source.
// Risk: a listed name is shown in part.
func TestARefusalAndAReplacedPinAreSaidBeforeTheyAreCut(t *testing.T) {
	t.Parallel()
	pad := strings.Repeat("x", 72) + " "
	hide := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	unread := func(string) string { return wordUnread }
	source := pad + "zorb quux"
	for _, c := range []struct {
		say   func(string) string
		holds string
	}{{hide, "<name>"}, {nil, "zorb..."}, {unread, wordUnread}} {
		pin := pinned{role: "parent", version: "1.0.0", source: source, say: c.say}
		if got := pin.formRefused(""); got == nil || !strings.Contains(got.Msg, c.holds) || c.say != nil && strings.Contains(got.Msg, "zorb") {
			t.Errorf("refusal: want %q in %v", c.holds, got)
		}
	}
	// a name stands as <name> before the cut, which ends between two words, so
	// the mark stays whole or goes whole
	if got := model.CutWords(pad+"<name> tail", len(pad)+3, "..."); got != strings.TrimSpace(pad)+"..." {
		t.Errorf("a mark across the cut: %q", got)
	}
	got := replacedLines(&model.Pin{Source: pad + "zorb quux"}, hide)[0]
	if !strings.Contains(got, "<name>") || strings.Contains(got, "zorb") {
		t.Errorf("replaced pin: %s", got)
	}
}
