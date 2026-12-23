package model

import (
	"fmt"
	"strings"
	"unicode"
)

// ShownApart is Shown with a space on each side of what is escaped, and each
// backslash doubled, so a word asked for in the names list is never joined to
// an escape's letters.
func ShownApart(text string) string {
	var b strings.Builder
	var was bool
	for i, r := range text {
		// a byte that is no UTF-8 reads as U+FFFD, and is not its three bytes
		bad := r == unicode.ReplacementChar && !strings.HasPrefix(text[i:], string(r))
		escaped := bad || Unshowable(r)
		if escaped != was && i > 0 {
			b.WriteByte(' ')
		}
		was = escaped
		switch {
		case bad:
			fmt.Fprintf(&b, "\\x%02x", text[i])
		case r == '\\':
			b.WriteString("\\\\")
		default:
			b.WriteString(Shown(string(r)))
		}
	}
	return b.String()
}
