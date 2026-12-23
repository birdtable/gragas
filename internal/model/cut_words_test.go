package model_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/model"
)

// TestATextCutAtALengthEndsBetweenTwoWords: a text within the limit stays as
// it is, and a longer one is cut before a white space, a / or a \.
//
// Risk: a message holds a part of a word that was cut.
func TestATextCutAtALengthEndsBetweenTwoWords(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text string
		most int
		want string
	}{
		"at the limit":                 {"one two", 7, "one two"},
		"one over it":                  {"one twos", 7, "one..."},
		"a word that ends at it":       {"one two six", 7, "one two..."},
		"a path":                       {"srv/rules/zorbquux/pin", 14, "srv/rules..."},
		"a first word over it":         {"zorbquux and", 5, "..."},
		"a rune across it":             {"ab cdé", 6, "ab..."},
		"a space of two bytes":         {"ab\u00a0cdef", 4, "ab..."},
		"an escape across it":          {`a ab\x41cd`, 6, "a..."},
		"an escaped backslash":         {`a ab\\ncd`, 5, "a ab..."},
		"an escaped space":             {`ab\ cdef`, 5, "ab..."},
		"a percent code across it":     {"a b%20c", 4, "a..."},
		"white space before the break": {"ab   cdefgh", 6, "ab..."},
	} {
		if got := model.CutWords(c.text, c.most, "..."); got != c.want {
			t.Errorf("%s: CutWords(%q, %d) = %q, want %q", name, c.text, c.most, got, c.want)
		}
	}
}

// TestAWordWithAnEscapeInItIsCutWhole: wherever the limit falls in a word that
// holds an escaped character, the whole word is left out.
//
// Risk: a message holds a part of a word that was cut.
func TestAWordWithAnEscapeInItIsCutWhole(t *testing.T) {
	t.Parallel()
	for _, rest := range []string{`\u0071uux`, `\U00000071uux`, `\x71uux`, `\161uux`, `\'quux`, `\"quux`, `\` + `\u0071uux`, `\` + `\x71uux`, `\` + `\'quux`} {
		word := "zorb" + rest
		text := "a " + word + " b"
		for most := len("a "); most < len("a ")+len(word); most++ {
			if got := model.CutWords(text, most, "..."); got != "a..." {
				t.Errorf("CutWords(%q, %d) = %q, want %q", text, most, got, "a...")
			}
		}
	}
}

// TestATextThatEndsInABackslashIsCut: a text one byte over the limit whose
// last byte is a backslash is cut as any other.
//
// Risk: a text that ends in a backslash is not cut.
func TestATextThatEndsInABackslashIsCut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		most int
		mark string
	}{{400, "…"}, {80, "..."}, {40, "..."}} {
		full := strings.Repeat("a", c.most)
		for name, r := range map[string]struct{ text, want string }{
			"one backslash": {full + `\`, full + c.mark},
			"two":           {full[1:] + `\\`, full[1:] + c.mark},
			"after a space": {"a " + full[3:] + ` \`, "a " + full[3:] + c.mark},
		} {
			if got := model.CutWords(r.text, c.most, c.mark); got != r.want {
				t.Errorf("%s at %d: CutWords(%q) = %q, want %q", name, c.most, r.text, got, r.want)
			}
		}
	}
}

// TestEveryShortTextIsCutWithinTheLimit: whatever a short text of breaks,
// letters and runes of two bytes holds, the cut is whole runes, and no longer
// than the limit and the mark.
func TestEveryShortTextIsCutWithinTheLimit(t *testing.T) {
	t.Parallel()
	const most, mark = 4, "..."
	texts := []string{""}
	for i := 0; i < len(texts); i++ {
		text := texts[i]
		got := model.CutWords(text, most, mark)
		if len(text) <= most && got != text || len(got) > most+len(mark) || !utf8.ValidString(got) {
			t.Errorf("CutWords(%q, %d) = %q", text, most, got)
		}
		for _, next := range []string{`\`, "/", " ", "x", "é"} {
			if len(text)+len(next) <= most+3 {
				texts = append(texts, text+next)
			}
		}
	}
}
