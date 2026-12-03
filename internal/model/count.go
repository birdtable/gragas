package model

import (
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/dustin/go-humanize/english"
)

// Count is n as a person reads it, 165,440 and not 165440 (cli.look.3). The
// shared kit's own helper draws the same, and host/term's tests hold the two
// to one another, so the command tree, which may not import the kit's look,
// says a number the way the terminal does.
func Count(n int) string { return humanize.Comma(int64(n)) }

// Plural is n and its noun, 1 rule, 2 rules, 3 people (cli.look.3). A noun
// ending in y after a consonant ends in ies, and person is people; the
// others take an s.
func Plural(n int, noun string) string {
	return english.Plural(n, noun, pluralOf(noun))
}

func pluralOf(noun string) string {
	if rest, ok := strings.CutSuffix(noun, "person"); ok && (rest == "" || strings.HasSuffix(rest, " ")) {
		return rest + "people"
	}
	if n := len(noun); n > 1 && noun[n-1] == 'y' && !strings.ContainsRune("aeiou", rune(noun[n-2])) {
		return noun[:n-1] + "ies"
	}
	return noun + "s"
}
