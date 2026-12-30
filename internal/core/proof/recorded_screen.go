package proof

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/canon"
)

// What a program sends a terminal beside its words. Each pattern is read in one pass, whatever the bytes are.
var (
	titleCode = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	screenOne = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|[()][0-9A-Za-z]|[78M=>])`)
	colorCode = regexp.MustCompile(`\x1b\[(?:[0-9;:]*;)?(?:3[0-8]|4[0-8]|9[0-7]|10[0-7])(?:[;:][0-9;:]*)?m`)
	deepColor = regexp.MustCompile(`\x1b\[(?:[0-9;:]*;)?(?:38|48)[;:][25][;:]`)
	moveCode  = regexp.MustCompile(`\x1b\[[0-9;]*[ABCDEFGHJKSTdfsu]|\x1b\[\?(?:25l|1049h)|\x1b[78M]|\x08`)
)

// plainText is s without the codes a terminal acts on.
func plainText(s string) string {
	return screenOne.ReplaceAllString(titleCode.ReplaceAllString(s, ""), "")
}

func escapes(s string) bool { return strings.Contains(s, "\x1b") }

// redraws says whether s moves the cursor or writes over a line: a carriage return is a line's end only before a line
// feed.
func redraws(s string) bool {
	if moveCode.MatchString(s) {
		return true
	}
	for {
		at := strings.IndexByte(s, '\r')
		if at < 0 {
			return false
		}
		s = strings.TrimLeft(s[at:], "\r")
		if !strings.HasPrefix(s, "\n") {
			return true
		}
	}
}

// screenLines is the lines of s without its codes.
func screenLines(s string) []string {
	return strings.Split(strings.ReplaceAll(plainText(s), "\r\n", "\n"), "\n")
}

// tooWide says whether a line of s is wider than width and could have been folded: it is more than one word, and each
// word would fit.
func tooWide(s string, width int64) bool {
	return slices.ContainsFunc(screenLines(strings.ReplaceAll(s, "\r", "\n")), func(l string) bool {
		if int64(utf8.RuneCountInString(l)) <= width {
			return false
		}
		words := strings.Fields(l)
		return len(words) > 1 && !slices.ContainsFunc(words, func(w string) bool { return int64(utf8.RuneCountInString(w)) > width })
	})
}

// indented is the lines of s that begin with white space and hold more, with no white space at their end.
func indented(s string) []string {
	var out []string
	for _, l := range screenLines(s) {
		if l = strings.TrimRightFunc(l, unicode.IsSpace); l != "" && strings.TrimLeftFunc(l, unicode.IsSpace) != l {
			out = append(out, l)
		}
	}
	return out
}

// drawnLine says whether a line of s is nothing but a drawn line, three signs of it or more.
func drawnLine(s string) bool {
	return slices.ContainsFunc(screenLines(s), func(l string) bool {
		run, longest := 0, 0
		for _, r := range l {
			switch {
			case r == '\u2500' || r == '\u2501' || r == '\u2550':
				run++
				longest = max(longest, run)
			case r > '\u2500' && r <= '\u257f' || unicode.IsSpace(r):
				run = 0
			default:
				return false
			}
		}
		return longest >= 3
	})
}

// wordsOf is each word and number of s, once.
func wordsOf(s string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsFuncSeq(plainText(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		out[w] = true
	}
	return out
}

// lacking is how many words of from are not in to. An output's words are taken once.
func (b *bench) lacking(from, to string) int64 {
	there, n := b.words(to), int64(0)
	for w := range b.words(from) {
		if !there[w] {
			n++
		}
	}
	return n
}

func (b *bench) words(s string) map[string]bool {
	w, ok := b.taken[s]
	if !ok {
		if b.taken == nil {
			b.taken = map[string]map[string]bool{}
		}
		w = wordsOf(s)
		b.taken[s] = w
	}
	return w
}

// jsonObject reads s as one JSON object. known is false where it is JSON that canon does not hold, a number past 2^53
// for one: then nothing can be said of it.
func jsonObject(s string) (o canon.Object, is, known bool) {
	v, err := canon.Decode([]byte(s))
	if err != nil {
		bad, ok := errors.AsType[*canon.Error](err)
		return nil, false, ok && bad.Kind == canon.BadSyntax
	}
	o, is = v.(canon.Object)
	return o, is, true
}

// pointers is the words of each `<program> help <topic>` in s, "help" the first of them. A word past the most an item's
// arguments hold is left out.
func pointers(s, program string) [][]string {
	var out [][]string
	open := program + " help "
	for from := 0; ; {
		at := strings.Index(s[from:], open)
		if at < 0 {
			return out
		}
		at += from
		from = at + len(open)
		if at > 0 && (s[at-1] == '-' || s[at-1] == '_' || asciiWord(s[at-1])) {
			continue
		}
		words, rest := []string{"help"}, s[from:]
		for len(words) < maxEach {
			n := topicWord(rest)
			if n == 0 {
				break
			}
			words = append(words, rest[:n])
			if rest = rest[n:]; !strings.HasPrefix(rest, " ") {
				break
			}
			rest = rest[1:]
		}
		if len(words) > 1 {
			out = append(out, words)
		}
	}
}

func asciiWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// topicWord is the length of the topic's word s begins with, small letters and hyphens after a letter; 0 where none.
func topicWord(s string) int {
	n := 0
	for n < len(s) && (s[n] >= 'a' && s[n] <= 'z' || n > 0 && s[n] == '-') {
		n++
	}
	return n
}
