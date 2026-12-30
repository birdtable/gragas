package proof

// The judge of the version a program says of itself.

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/canon"
)

// judgeVersionAgrees holds each version-json against each version of the same program.
func judgeVersionAgrees(b *bench) {
	if all, ok := b.cases("version", "version-json"); ok {
		eachProgram(all["version"], all["version-json"], b.versionAgrees)
	}
}

func (b *bench) versionAgrees(versions, objects []shown) {
	if len(versions) == 0 || len(objects) == 0 {
		b.lacks("the cases version and version-json of each program")
		return
	}
	read := func(all []shown) []shown {
		return slices.DeleteFunc(all, func(s shown) bool {
			fits := b.short(s)
			b.ran(s.exits(0), s.RecordItem, nil, "case "+s.name()+": the command failed")
			return !b.tells(s, false) || !fits
		})
	}
	said := read(versions)
	for _, s := range read(objects) {
		o, is, known := jsonObject(s.out)
		b.ran(known, s.RecordItem, nil, "case version-json: stdout is JSON that is not read here")
		b.ran(len(o) <= maxEach, s.RecordItem, nil, "case version-json: more than 64 keys")
		b.fault(known && !is, s, "stdout is not one JSON object")
		if len(o) > maxEach {
			continue
		}
		for _, v := range said {
			n := unsaidTexts(o, v.out)
			b.faults(n > 0, s, "a text that --version does not print", n)
		}
	}
}

// unsaidTexts is how many texts of o do not stand in said. An empty text says nothing, so it counts as said.
func unsaidTexts(o canon.Object, said string) int64 {
	n := int64(0)
	for _, v := range o {
		if s, ok := v.(canon.String); ok && s != "" && !stands(said, string(s)) && !shorterCommit(said, string(s)) {
			n++
		}
	}
	return n
}

// versionText is a text that holds a version.
var versionText = regexp.MustCompile(`[0-9]\.[0-9]`)

// stands says whether s stands in said as a whole word, with a v before a number left out on either side. A number at
// an end of s does not stand beside a dot and a further number, nor a text that holds a version before a further part after "-", "+" or ".".
func stands(said, s string) bool {
	version := versionText.MatchString(s)
	if len(s) > 1 && s[0] == 'v' && digit(s[1]) {
		s = s[1:]
	}
	for from := 0; ; {
		at := strings.Index(said[from:], s)
		if at < 0 {
			return false
		}
		at += from
		from = at + 1
		start, after := at, said[at+len(s):]
		if start > 0 && said[start-1] == 'v' && digit(s[0]) {
			start--
		}
		before := said[:start]
		if endsInWord(before) || beginsWord(after) {
			continue
		}
		if version && after != "" && strings.ContainsRune("-+.", rune(after[0])) && beginsWord(after[1:]) {
			continue
		}
		if digit(s[len(s)-1]) && len(after) > 1 && after[0] == '.' && digit(after[1]) {
			continue
		}
		if digit(s[0]) && len(before) > 1 && before[len(before)-1] == '.' && digit(before[len(before)-2]) {
			continue
		}
		return true
	}
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

func beginsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return wordRune(r)
}

func endsInWord(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return wordRune(r)
}

// shorterCommit says whether s and a word of said are one commit, the shorter of seven digits or more.
func shorterCommit(said, s string) bool {
	hex := func(w string) bool { return len(w) >= 7 && strings.Trim(w, "0123456789abcdef") == "" }
	return hex(s) && slices.ContainsFunc(strings.FieldsFunc(said, func(r rune) bool { return !wordRune(r) }), func(w string) bool {
		return hex(w) && (strings.HasPrefix(w, s) || strings.HasPrefix(s, w))
	})
}
