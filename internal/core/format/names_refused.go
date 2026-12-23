package format

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// errUnread is a line that is refused for how it is written: gragas can't be
// sure what it means.
var errUnread = errors.New("the line cannot be read")

// errFlag is a line that sets a flag, which no line needs: case is ignored.
var errFlag = errors.New("the line sets a flag")

// errBracket is a bare [ inside a set, which gragas can't be sure of.
var errBracket = errors.New("the line holds a bare [ inside a set")

// errClose is a ] that stands first in a set, which gragas can't be sure of.
var errClose = errors.New("the line holds a ] that stands first in a set")

var (
	// letterEscape is the escapes of a letter a line may hold, each spelled for
	// regexp as it is.
	letterEscape = regexp.MustCompile(`^(?:[bBdDwWtnrfv]|x[0-9A-Fa-f]{2})`)
	unicodeSpelt = regexp.MustCompile(`^u([0-9A-Fa-f]{4})`)
	asciiMark    = regexp.MustCompile(`^[^0-9A-Za-z]`)
	// flags is a group that sets or clears a flag.
	flags = regexp.MustCompile(`^\(\?[imsU-]+[:)]`)
)

// space is what \s takes: regexp's own is ASCII and leaves the vertical tab
// out.
const space = `\t-\r \p{Z}\x{feff}`

// respelt is a line written for regexp.
type respelt struct {
	out   strings.Builder
	inSet bool
}

// respell is text as regexp is to compile it. It refuses a flag, a bare [
// inside a set, a ] first in one, and an escape of a letter or a digit outside those a line may hold.
func respell(text string) (string, error) {
	r := &respelt{}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\\':
			n, err := r.escape(text[i+1:])
			if err != nil {
				return "", err
			}
			i += n
			continue
		case '[':
			if r.inSet {
				return "", errBracket
			}
			if strings.HasPrefix(strings.TrimPrefix(text[i+1:], "^"), "]") {
				return "", errClose
			}
			if err := checkSet(strings.TrimPrefix(text[i+1:], "^")); err != nil {
				return "", err
			}
			r.inSet = true
		case ']':
			r.inSet = false
		case '(':
			if !r.inSet && flags.MatchString(text[i:]) {
				return "", errFlag
			}
		}
		r.out.WriteByte(text[i])
	}
	return r.out.String(), nil
}

// escape writes the escape that rest follows the backslash of, and says how
// much of rest it took.
func (r *respelt) escape(rest string) (int, error) {
	switch {
	case rest == "":
		r.out.WriteString(`\`)
		return 0, nil
	case rest[0] == 's' && r.inSet:
		r.out.WriteString(space)
		return 1, nil
	case rest[0] == 's':
		r.out.WriteString("[" + space + "]")
		return 1, nil
	case rest[0] == 'S' && !r.inSet:
		r.out.WriteString("[^" + space + "]")
		return 1, nil
	}
	if m := unicodeSpelt.FindStringSubmatch(rest); m != nil {
		code, err := strconv.ParseUint(m[1], 16, 32)
		if err != nil || code >= 0xD800 && code <= 0xDFFF {
			return 0, errUnread
		}
		r.out.WriteString(`\x{` + m[1] + `}`)
		return len(m[0]), nil
	}
	m := letterEscape.FindString(rest)
	if m == "" && !asciiMark.MatchString(rest) {
		return 0, errUnread
	}
	if m == "" {
		m = rest[:1]
	}
	r.out.WriteString(`\` + m)
	return len(m), nil
}
