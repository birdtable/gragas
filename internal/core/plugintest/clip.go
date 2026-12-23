package plugintest

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// clipAt is how much of an answer a failure shows.
const clipAt = 200

// clip is s cut to clipAt bytes, marked where it is cut: after the last member
// that ends within them, or between two words, whichever keeps more.
func clip(s string) string {
	if len(s) <= clipAt {
		return s
	}
	words, members := model.CutWords(s, clipAt, ""), s[:lastMember(s[:clipAt+1])]
	if len(members) > len(words) {
		words = members
	}
	return words + "..."
}

// lastMember is where the last comma of the JSON text s stands that ends a
// string, an object or a list, or 0. A comma inside a string ends none.
func lastMember(s string) int {
	at, inString := 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case inString && c == '\\':
			i++ // what an escape holds ends no string
		case c == '"':
			inString = !inString
		case c == ',' && !inString && i > 0 && strings.IndexByte(`"}]`, s[i-1]) >= 0:
			at = i
		}
	}
	return at
}
