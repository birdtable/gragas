package coreapi

import "strings"

// blankComments is JSON text with its comments, and the tabs outside its
// strings, blanked, so that the one reader of configs takes it.
func blankComments(text string) string {
	out := []byte(text)
	quoted := false
	for i := 0; i < len(out); i++ {
		switch {
		case quoted && out[i] == '\\':
			i++
		case out[i] == '"':
			quoted = !quoted
		case quoted:
		case out[i] == '\t':
			out[i] = ' '
		case strings.HasPrefix(text[i:], "//"):
			for ; i < len(out) && out[i] != '\n' && out[i] != '\r'; i++ {
				// the two other ends of a line, which are no space to a reader
				if strings.HasPrefix(text[i:], "\u2028") || strings.HasPrefix(text[i:], "\u2029") {
					out[i], out[i+1], out[i+2] = ' ', ' ', ' '
					i += 2
					break
				}
				out[i] = ' '
			}
		case strings.HasPrefix(text[i:], "/*"):
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return text // left as it is, so that it is not read as whole
			}
			for stop := i + end + 4; i < stop; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
		}
	}
	return string(out)
}
