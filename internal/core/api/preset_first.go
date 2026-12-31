package coreapi

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
)

// firstDifferenceAt is firstDifference as say lets it be said, with the maker
// named in full.
func firstDifferenceAt(have, want []byte, makes string, say func(string) string) string {
	return firstDifference(have, want, inWords(makes))(say)
}

// inWords is text of gragas's own, which holds no other's word to hide.
func inWords(text string) project.Said { return func(func(string) string) string { return text } }

// firstDifference names the first line at which have is not want: its number,
// what the tree holds there and what makes, the maker, has, each said and then
// cut to a short quote. A file that ends early or runs on names the missing or
// extra line.
func firstDifference(have, want []byte, makes project.Said) project.Said {
	h, w := strings.SplitAfter(string(have), "\n"), strings.SplitAfter(string(want), "\n")
	for i := 0; i < max(len(h), len(w)); i++ {
		var a, b string
		if i < len(h) {
			a = h[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a == b {
			continue
		}
		switch {
		case i >= len(h) || a == "":
			return func(say func(string) string) string {
				return fmt.Sprintf("line %d is missing: %s %s", i+1, makes(say), saidLine(b, say))
			}
		case i >= len(w) || b == "":
			return func(say func(string) string) string {
				return fmt.Sprintf("line %d is not one %s: it holds %s", i+1, makes(say), saidLine(a, say))
			}
		}
		return func(say func(string) string) string {
			return fmt.Sprintf("line %d holds %s, %s %s", i+1, saidLine(a, say), makes(say), saidLine(b, say))
		}
	}
	return inWords("the bytes differ")
}

// saidLine is line as say lets it be said, each value in it apart, then word by
// word and with its own end off while it is asked for, and then quoted. A line
// that holds a login in an address is not said at all, with a names list or with
// none, and a login with no scheme is hidden in it: the line is judged whole.
func saidLine(line string, say func(string) string) string {
	said, shown := saidFileLine(line, say)
	if !shown {
		return said
	}
	return quoteLine(said)
}

// saidFileLine is the text of a line of a file as say lets it be said, not quoted;
// false where it holds a login, and then none of it is said.
func saidFileLine(line string, say func(string) string) (string, bool) {
	if holdsLogin(line) {
		return loginNotShown, false
	}
	return saidWords(saidValues(sayNoLogin(line), say), say), true
}

// saidValues is a line of a file as say lets it be said between the marks that
// a config file sets a value apart with: what stands between quote marks, commas
// and brackets, each side of a = or a : in that, and each of its words part by
// part as a folder. What is made of the parts of one is asked for again, for a
// name that goes over them.
func saidValues(line string, say func(string) string) string {
	return betweenMarks(line, "\"'`,()[]{}", func(value string) string {
		return saidWords(betweenMarks(value, "=:", func(side string) string {
			return eachWord(side, say, func(word string) string { return saidFolder(word, say) })
		}), say)
	})
}

// betweenMarks is text with said over what stands between any two of marks,
// each of them one byte, and the marks as they were.
func betweenMarks(text, marks string, said func(string) string) string {
	var b strings.Builder
	for {
		i := strings.IndexAny(text, marks)
		if i < 0 {
			return b.String() + said(text)
		}
		b.WriteString(said(text[:i]) + text[i:i+1])
		text = text[i+1:]
	}
}

// quoteLine is line quoted, its newline kept visible, cut to 60 bytes.
func quoteLine(line string) string {
	const most = 60
	if len(line) > most {
		return strconv.Quote(line[:most]) + "…"
	}
	return strconv.Quote(line)
}
