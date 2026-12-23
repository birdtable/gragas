package model

import (
	"strings"
	"unicode"
)

// CutWords is s, or, where s is longer than most bytes, its start up to the
// last white space, / or \ that stands within them, followed by mark. A first
// word longer than that is left out whole, and mark stands alone. So a cut
// ends between two words, never inside a rune, an escape or a %XX.
func CutWords(s string, most int, mark string) string {
	if len(s) <= most {
		return s
	}
	end := most + 1
	for {
		end = strings.LastIndexFunc(s[:end], func(r rune) bool {
			return r == '/' || r == '\\' || unicode.IsSpace(r)
		})
		if end < 0 {
			return mark
		}
		if s[end] != '\\' || !inWord(strings.TrimLeft(s[end:], `\`)) {
			break
		}
	}
	// a backslash before the cut escapes what would be left out
	for end > 0 && s[end-1] == '\\' {
		end--
	}
	return strings.TrimRightFunc(s[:end], unicode.IsSpace) + mark
}

// inWord says that rest, what follows a run of backslashes, is the rest of an
// escape of one character of a word, so the run stands inside that word. A run
// that ends the text begins none.
func inWord(rest string) bool {
	return rest != "" && (strings.IndexByte(`uUx'"`, rest[0]) >= 0 || rest[0] >= '0' && rest[0] <= '9')
}
