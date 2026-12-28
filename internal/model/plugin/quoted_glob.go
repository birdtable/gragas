package plugin

import (
	"regexp"
	"strings"
)

// quotedGlob is a glob in double quotes as a run line may hold one, as the
// manifest schema's patterns say it: a * or a set in braces, among letters,
// digits and . / _ - , alone. A set holds a comma, so no placeholder of gragas
// is one; nothing in the word is expanded or run by a shell.
var quotedGlob = regexp.MustCompile(`"[A-Za-z0-9._/,-]*(\*|\{[A-Za-z0-9._/*-]*(,[A-Za-z0-9._/*-]*)+\})([A-Za-z0-9._/,*-]|\{[A-Za-z0-9._/*-]*(,[A-Za-z0-9._/*-]*)+\})*"`)

// HoldsGlob says whether line holds a quoted glob.
func HoldsGlob(line string) bool { return quotedGlob.MatchString(line) }

// FillLine is Fill over a run line: a quoted glob is written as it stands, its
// braces being no placeholder.
func FillLine(line string, vals map[string]string) (string, error) {
	var b strings.Builder
	at := 0
	for _, g := range append(quotedGlob.FindAllStringIndex(line, -1), []int{len(line), len(line)}) {
		filled, err := Fill(line[at:g[0]], vals)
		if err != nil {
			return "", err
		}
		b.WriteString(filled)
		b.WriteString(line[g[0]:g[1]])
		at = g[1]
	}
	return b.String(), nil
}

// SameQuotes is text with each quoted glob of command that it holds in single
// quotes written in double quotes: a shell takes the two as one word. A glob
// with no quote stays as it is, since the shell expands it. Only a quote that
// starts a word is rewritten: an escaped one opens nothing, and writing over it
// would change what the text after it stands inside.
func SameQuotes(text, command string) string {
	for _, g := range quotedGlob.FindAllString(command, -1) {
		single := regexp.MustCompile(`(^|[ \t\n])` + regexp.QuoteMeta("'"+g[1:len(g)-1]+"'"))
		text = single.ReplaceAllString(text, "${1}"+g)
	}
	return text
}
