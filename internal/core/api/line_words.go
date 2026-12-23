package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// saidFolder is a folder a person typed as say lets it be said, part by part at
// the mark of either system, so that no system is asked for, and then whole.
func saidFolder(folder string, say func(string) string) string {
	return saidBy("/", folder, func(part string) string { return saidBy(`\`, part, say) })
}

// saidWords is text as say lets it be said, word by word, then without the
// white space around it, and then whole. A word ends at any white space, and
// each piece of that stands as it was: an anchored line of a names list finds
// no name that is asked for with a newline or a tab beside it.
func saidWords(text string, say func(string) string) string { return eachWord(text, say, say) }

// saidSentence is a sentence with words of others in it as say lets it be said:
// as saidWords, with each word asked for without the marks a sentence puts
// around it, and part by part as a folder.
func saidSentence(text string, say func(string) string) string {
	const open, closing = "\"'`(", "\"'`),:;."
	return eachWord(text, say, func(word string) string {
		inner := strings.TrimRight(strings.TrimLeft(word, open), closing)
		before, after, _ := strings.Cut(word, inner)
		return saidFolder(before+saidFolder(inner, say)+after, say)
	})
}

// eachWord is text with word over each of its words, and say over what that
// makes, without the white space around it and then whole.
func eachWord(text string, say, word func(string) string) string {
	var said strings.Builder
	rest := text
	for w := range strings.FieldsSeq(text) {
		space, after, _ := strings.Cut(rest, w)
		said.WriteString(space + word(w))
		rest = after
	}
	whole := said.String() + rest
	before, after, _ := strings.Cut(whole, strings.TrimSpace(whole))
	return say(before + say(strings.TrimSpace(whole)) + after)
}

// HidesLine is whether the names list hides a part of line, the line to type
// that is made of argv: a person would type the mask, or read in it the name
// another line hides. Each word is asked for before it is quoted, since quoting
// splits a name (hidesWord). A list that cannot be read hides every line, and is
// the error.
func HidesLine(owned port.Owned, namesFile string, argv []string, line string) (bool, error) {
	say, err := planWords(owned, namesFile)
	if err != nil {
		return true, err
	}
	return say(line) != line || slices.ContainsFunc(argv, func(word string) bool { return hidesWord(word, say) }), nil
}

// hidesWord is whether say hides a part of word, one word of a line to type,
// asked for as an answer says it: whole, on each side of its first =, as a
// folder and as a sentence.
func hidesWord(word string, say func(string) string) bool {
	name, value, _ := strings.Cut(word, "=")
	return slices.ContainsFunc([]string{word, name, value}, func(of string) bool {
		return saidFolder(of, say) != of || saidSentence(of, say) != of
	})
}

// losesWord is whether say hides a part of line, a line to type that is one
// text: the whole of it, or one of the words its spaces part.
func losesWord(line string, say func(string) string) bool {
	return say(line) != line || slices.ContainsFunc(strings.Fields(line), func(word string) bool { return hidesWord(word, say) })
}

// withLine is why with line, the one to type, behind it, for a row that is
// masked later: a line that would lose a word there is not given.
func withLine(why, line string, say func(string) string) string {
	if losesWord(line, say) {
		return why
	}
	return why + "; type " + line
}
