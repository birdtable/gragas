package project

import "strings"

// Said is a line made from the words it holds, each passed through say: the
// line a plan holds with asHeld, and the one a screen shows with the mask of
// the names list. A word is masked before it is escaped or joined to others.
type Said func(say func(string) string) string

// asHeld says a word as it is.
func asHeld(text string) string { return text }

// SaidBy is text as say has it, part by part between each sep, so the parts
// around a hidden one stand, and then as a whole, for a name that goes over
// more than one part.
func SaidBy(sep, text string, say func(string) string) string {
	parts := strings.Split(text, sep)
	for i, part := range parts {
		parts[i] = say(part)
	}
	return say(strings.Join(parts, sep))
}

// saidLines are lines as say has them: each by its maker in said, and one past
// said's end as a finished line.
func saidLines(lines []string, said []Said, say func(string) string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		if i < len(said) {
			out[i] = said[i](say)
			continue
		}
		out[i] = say(line)
	}
	return out
}
