package format

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// errWord and errDash are sets gragas can't be sure it means as written.
var (
	errWord = errors.New(`the line holds \w or \W in a set beside a character it can't stand with`)
	errDash = errors.New("the line holds an escaped - at the end of a range")
)

// member is one thing a set holds: a character, or a class written as \w.
type member struct {
	r       rune
	class   byte
	escaped bool
}

// checkSet refuses a set, given as what follows its [ and ^: \w beside a
// character outside ASCII, \W beside a letter or beside \w, and an escaped -
// at either end of a range.
func checkSet(body string) error {
	set := members(body)
	word := slices.ContainsFunc(set, func(m member) bool { return m.class == 'w' })
	other := slices.ContainsFunc(set, func(m member) bool { return m.class == 'W' })
	switch {
	case word && other:
		return errWord
	case word && slices.ContainsFunc(set, func(m member) bool { return m.class == 0 && m.r >= utf8.RuneSelf }):
		return errWord
	case other && slices.ContainsFunc(set, func(m member) bool { return m.class == 0 && unicode.IsLetter(m.r) }):
		return errWord
	}
	for i := 0; i+2 < len(set); i++ {
		lo, dash, hi := set[i], set[i+1], set[i+2]
		if dash.class != 0 || dash.r != '-' || dash.escaped || lo.class != 0 || hi.class != 0 {
			continue
		}
		if lo.escaped && lo.r == '-' || hi.escaped && hi.r == '-' {
			return errDash
		}
		if other && (lo.r <= 'Z' && hi.r >= 'A' || lo.r <= 'z' && hi.r >= 'a') {
			return errWord
		}
		i += 2
	}
	return nil
}

// members reads the set that body starts, up to its ].
func members(body string) []member {
	var set []member
	for i := 0; i < len(body) && body[i] != ']'; {
		var m member
		var n int
		if body[i] == '\\' && i+1 < len(body) {
			m, n = escapedMember(body[i+1:])
			n++
		} else {
			m.r, n = utf8.DecodeRuneInString(body[i:])
		}
		set, i = append(set, m), i+n
	}
	return set
}

// escapedMember is what the escape that rest follows the backslash of puts in
// a set, and how much of rest it is.
func escapedMember(rest string) (member, int) {
	c := rest[0]
	m := member{r: rune(c), escaped: true}
	digits := map[byte]int{'u': 4, 'x': 2}[c]
	switch {
	case digits > 0 && len(rest) > digits:
		if v, err := strconv.ParseUint(rest[1:1+digits], 16, 16); err == nil {
			m.r = rune(v)
			return m, 1 + digits
		}
	case strings.ContainsRune("tnrfv", rune(c)):
		m.r = ' '
	case c < utf8.RuneSelf && (unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c))):
		m.class = c
	}
	return m, 1
}
