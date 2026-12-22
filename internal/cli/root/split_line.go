package root

import "errors"

// splitLine is the words of a command line as applies and commandLine quote
// them: a word in single quotes is taken as it stands, '\” within it is a
// quote, and words are split at spaces and tabs.
func splitLine(line string) ([]string, error) {
	var words []string
	var w []byte
	in, quoted := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case in && c == '\'':
			in = false
		case in:
			w = append(w, c)
		case c == '\'':
			in, quoted = true, true
		case c == '\\' && i+1 < len(line) && line[i+1] == '\'':
			w = append(w, '\'')
			i++
		case c == ' ' || c == '\t':
			if len(w) > 0 || quoted {
				words = append(words, string(w))
			}
			w = w[:0]
			quoted = false
		default:
			w = append(w, c)
		}
	}
	if in {
		return nil, errors.New("a quote is not closed")
	}
	if len(w) > 0 || quoted {
		words = append(words, string(w))
	}
	return words, nil
}
