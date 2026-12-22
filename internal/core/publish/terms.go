package publish

import (
	"regexp"
	"strings"
)

// termWords finds a term's slug as words, a hyphen also read as a space, in any
// case.
func termWords(slug string) *regexp.Regexp {
	return regexp.MustCompile("(?i)" + strings.ReplaceAll(regexp.QuoteMeta(slug), "-", "[- ]"))
}

// termUsed answers whether text uses the term: its words stand in it with no
// ASCII letter or digit before or after them. The explorer's terms view decides
// the same way, and both read one table of cases.
func termUsed(words *regexp.Regexp, text string) bool {
	for from := 0; from < len(text); {
		at := words.FindStringIndex(text[from:])
		if at == nil {
			return false
		}
		start, end := from+at[0], from+at[1]
		if (start == 0 || !asciiWord(text[start-1])) && (end == len(text) || !asciiWord(text[end])) {
			return true
		}
		// a match that fails may overlap one that holds
		from = start + 1
	}
	return false
}

func asciiWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
