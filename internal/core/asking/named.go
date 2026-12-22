package asking

import (
	"fmt"
	"slices"
	"strings"
)

const (
	letters = "abcdefghijklmnopqrstuvwxyz"
	digits  = "0123456789"
	// word are the letters a parameter's name is made of.
	word = letters + "ABCDEFGHIJKLMNOPQRSTUVWXYZ" + digits + "_"
)

// IsName reports whether typed names a saved query: a-z first, then a-z, 0-9
// and hyphens. No SELECT has that form.
func IsName(typed string) bool {
	return typed != "" && strings.IndexByte(letters, typed[0]) >= 0 && strings.Trim(typed, letters+digits+"-") == ""
}

// Params are the names sql reads by $name, each once, in the order they first
// stand. A quoted text, one between $$ or $tag$ among them, a quoted name and a
// comment hold none, and neither does a $ inside a name.
func Params(sql string) []string {
	var out []string
	for i := 0; i < len(sql); i++ {
		rest := sql[i:]
		switch {
		case rest[0] == '\'' || rest[0] == '"':
			// A doubled quote ends one text and starts the next.
			i += past(rest[1:], rest[:1])
		case strings.HasPrefix(rest, "--"):
			i += past(rest[1:], "\n")
		case strings.HasPrefix(rest, "/*"):
			i += 1 + past(rest[2:], "*/")
		case rest[0] == '$' && i > 0 && strings.IndexByte(word, sql[i-1]) >= 0:
			i += len(rest) - len(strings.TrimLeft(rest, word+"$")) - 1
		case rest[0] == '$':
			name := rest[1 : len(rest)-len(strings.TrimLeft(rest[1:], word))]
			if strings.HasPrefix(rest[1+len(name):], "$") {
				quote := rest[:len(name)+2]
				i += len(quote) - 1 + past(rest[len(quote):], quote)
				continue
			}
			if name != "" && strings.IndexByte(digits, name[0]) < 0 && !slices.Contains(out, name) {
				out = append(out, name)
			}
			i += len(name)
		}
	}
	return out
}

// past is how many bytes of s run to the end of the first end in it, all of
// them where it holds none.
func past(s, end string) int {
	if at := strings.Index(s, end); at >= 0 {
		return at + len(end)
	}
	return len(s)
}

// near is how many letters a typed name may differ by and still be taken for
// a slip.
const near = 2

// Nearest is the name of set closest to name, or "" where none is close.
func Nearest(set []Query, name string) string {
	best, at := "", min(near+1, len(name))
	for _, q := range set {
		if d := distance(name, q.Name); d < at {
			best, at = q.Name, d
		}
	}
	return best
}

// listed is how many names a message lists before it counts the rest.
const listed = 10

// Names says the names of set, at most ten, then how many more there are.
func Names(set []Query) string {
	var out []string
	for _, q := range set[:min(len(set), listed)] {
		out = append(out, q.Name)
	}
	said := strings.Join(out, ", ")
	if more := len(set) - len(out); more > 0 {
		said += fmt.Sprintf(" and %d more", more)
	}
	return said
}

// distance is the Levenshtein distance of a and b.
func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diag := row[0]
		row[0] = i + 1
		for j := range len(b) {
			cost := 1
			if a[i] == b[j] {
				cost = 0
			}
			diag, row[j+1] = row[j+1], min(row[j+1]+1, row[j]+1, diag+cost)
		}
	}
	return row[len(b)]
}
