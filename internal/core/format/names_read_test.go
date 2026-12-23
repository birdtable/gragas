package format

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

const bs = "\x5c"

// TestAWrittenCodeIsReadAsItsCharacter: a name with a sign that shows nothing
// is hidden as it stands, quoted, quoted twice and written apart, and a text
// with such codes and no listed name stays as it is. Risk: a listed name that
// leaves in a quoted error.
func TestAWrittenCodeIsReadAsItsCharacter(t *testing.T) {
	t.Parallel()
	n, err := ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, sign := range map[string]string{"a zero width space": "\u200b", "a variation selector": "\ufe0f", "two signs": "\u200b\ufe0f", "a joiner of no class Cf": "\u034f", "a control": "\x01"} {
		plain := "zorb" + sign + "quux"
		for how, text := range map[string]string{
			"plain": plain, "quoted": fmt.Sprintf("no %q here", plain),
			"quoted twice": fmt.Sprintf("%q", fmt.Sprintf("%q", plain)), "apart": "no " + model.ShownApart(plain) + " here",
		} {
			if got := n.Mask(text); got != MaskedName {
				t.Errorf("%s, %s: %+q is masked %+q", name, how, text, got)
			}
		}
	}
	for _, text := range []string{`a \u200b b`, "C:" + bs + "out" + bs + "u1234 and " + bs + "x41", `a\tb \n c \U0000fe0f`} {
		if got := n.Mask(text); got != text {
			t.Errorf("%q is masked %q", text, got)
		}
	}
	path := "C:" + bs + "out" + bs + "u1234 holds "
	if got, want := n.Mask(path+"zorbquux today"), path+MaskedName+" today"; got != want {
		t.Errorf("a path beside a name is masked %q, want %q", got, want)
	}
}

// TestAListedNameIsReadAsItShows: a listed name is hidden as a reader of the
// text sees it, and a text with no listed name stays as it is. Risk: a listed
// name that leaves in the text of a file or of a row.
func TestAListedNameIsReadAsItShows(t *testing.T) {
	t.Parallel()
	n, err := ParseNames([]byte("acme/widget\n"))
	if err != nil {
		t.Fatal(err)
	}
	// each form stands between the two words of the listed name, and between two
	// others
	for _, form := range []string{
		`\/`, bs + bs + "/", `\u005c/`,
		"%2f", "%2F", "%252f", "%252F", `\u00252F`, "%25%32%46",
		"&#47;", "&#047;", "&#x2f;", "&#x2F;", "&#X2f;", "&#X2F;", "&sol;", "&amp;#47;", "&amp;#x2F;", "&amp;sol;", `\&#47;`, `\%252F`,
	} {
		if text := "acme" + form + "widget"; n.Mask(text) != MaskedName {
			t.Errorf("%q is masked %q", text, n.Mask(text))
		}
		if text := "a" + form + "b"; n.Mask(text) != text {
			t.Errorf("%q is masked %q", text, n.Mask(text))
		}
	}
	for _, text := range []string{`{"repo":"acme\/widget"}`, `{"path":"a\/b"}`, "https://h.test/a%2Fb?next=%252Fdocs&#47;c"} {
		if got, hidden := n.Mask(text), strings.Contains(text, "acme"); hidden != (got == MaskedName) || !hidden && got != text {
			t.Errorf("%q is masked %q", text, got)
		}
	}
}

// TestANameHeldByItsHashIsReadAsItShows: a name of two words that the list
// holds by its hash is hidden as a reader of the text sees it, and two other
// words written so stay as they are. Risk: a listed name that leaves because
// the list holds its hash and no pattern.
func TestANameHeldByItsHashIsReadAsItShows(t *testing.T) {
	t.Parallel()
	n, err := ParseNames([]byte(hashOf("zorb quux") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{"%252F", "&#x2F;"} {
		if text := "see zorb" + form + "quux here"; n.Mask(text) != MaskedName {
			t.Errorf("%q is masked %q", text, n.Mask(text))
		}
		if text := "see stand" + form + "in here"; n.Mask(text) != text {
			t.Errorf("%q is masked %q", text, n.Mask(text))
		}
	}
}

// TestATextIsReadAsEachWriterWroteIt: ShownApart adds a space on each side of
// a code, %q and Shown add none, so there a space is the text's own, and a
// line end they wrote parts two words. Risk: a listed name that leaves joined
// to its neighbour.
func TestATextIsReadAsEachWriterWroteIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ line, text string }{
		{"zorb quux", "zorb\u200b quux"},
		{"zorb quux", "zorb \u200bquux"},
		{"^zorbquux$", "a \u200b zorb\u200bquux"},
		{"^zorbquux$", "a\nzorb\u200bquux"},
		{"^zorbquux$", "a\r\n\tzorb\u200bquux"},
	} {
		n, err := ParseNames([]byte(c.line + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		for how, text := range map[string]string{"quoted": fmt.Sprintf("%q", c.text), "shown": model.Shown(c.text)} {
			if n.Mask(c.text) == c.text || n.Mask(text) != MaskedName {
				t.Errorf("%s, %s: %+q is masked %+q", c.line, how, text, n.Mask(text))
			}
		}
	}
	n, err := ParseNames([]byte("nova\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := n.Mask("C:" + bs + "no\u200bva"); got != MaskedName {
		t.Errorf("a folder that begins like a line end is masked %+q", got)
	}
	page := "a " + bs + "nb " + bs + "u200b c, C:" + bs + "temp\n"
	if got := n.Mask(page); got != page {
		t.Errorf("a page with no name is masked %q", got)
	}
}
