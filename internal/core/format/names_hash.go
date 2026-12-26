package format

import (
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// The hashed form of the names list (supply.secrets.4). A line of exactly 64
// hexadecimal digits is the SHA-256 of one name: its words folded to lower
// case and joined by one space, or, for a name of several words, the same
// words run together. It is the line hatch names hash writes for the
// push scan, so one file serves that scan and this check, and it follows the
// scan's reading of a text word for word: a word is a run of letters, marks
// and digits, split where its case turns, and a name is a run of one to
// MaxNameWords words. The scan reads two cases that this check does not: a
// name whose words are joined by hyphens, hashed as written, and a name that
// stands right against a letter of another script. A line that begins with 64
// hexadecimal digits and holds more is refused: as a regular expression it
// would never find its name. Any other line of the file stays a regular
// expression.
// The list holds no name in the clear, and a finding never prints one: it
// says MaskedName where the name was.

// MaxNameWords is the most words a hashed name holds, and the longest run of
// words a text is hashed in.
const MaxNameWords = 4

// MaskedName stands in a finding for a name found by its hash.
const MaskedName = "<name>"

var (
	hashLine  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	hashStart = regexp.MustCompile(`^[0-9a-fA-F]{64}`)
)

// errHashTail is a line that begins as a hashed name and holds more, such as
// the letter count the scan's hasher writes on request.
var errHashTail = errors.New("the line holds more than a hash")

// isHashLine is whether a trimmed line of a names file is a hashed name.
func isHashLine(s string) bool { return hashLine.MatchString(s) }

// span is one word of a text, folded to lower case.
type span struct{ word string }

// The patterns words splits text by: a run of letters, marks and digits;
// within it, a part, upper-case letters and then the rest; and a part's
// upper-case head, and the lower-case letter that may follow it.
var (
	wordRun   = regexp.MustCompile(`[\p{L}\p{M}\p{Nd}]+`)
	casePart  = regexp.MustCompile(`[\p{Lu}\p{Lt}]*[^\p{Lu}\p{Lt}]*`)
	upperHead = regexp.MustCompile(`^[\p{Lu}\p{Lt}]+`)
	lowerNext = regexp.MustCompile(`^\p{Ll}`)
)

// words is text's words, each folded to lower case, and, separately, each run
// that splits into more than one, folded whole, so a name written run
// together is found as one word.
func words(text string) (parts, wholes []span) {
	for _, run := range wordRun.FindAllStringIndex(text, -1) {
		seg := splitParts(text[run[0]:run[1]])
		parts = append(parts, seg...)
		if len(seg) > 1 {
			wholes = append(wholes, span{strings.ToLower(text[run[0]:run[1]])})
		}
	}
	return parts, wholes
}

// splitParts splits a run of letters, marks and digits where its case turns:
// before an upper-case letter that follows a lower-case one or a digit, and
// before the last of two or more upper-case letters that a lower-case one
// follows, so HTTPServer is HTTP and Server.
func splitParts(run string) []span {
	var out []span
	for _, m := range casePart.FindAllStringIndex(run, -1) {
		seg := run[m[0]:m[1]]
		if seg == "" {
			continue
		}
		head := upperHead.FindString(seg)
		if rs := []rune(head); len(rs) > 1 && lowerNext.MatchString(seg[len(head):]) {
			at := len(head) - len(string(rs[len(rs)-1]))
			out = append(out, span{strings.ToLower(seg[:at])}, span{strings.ToLower(seg[at:])})
			continue
		}
		out = append(out, span{strings.ToLower(seg)})
	}
	return out
}

// holdsHash is whether the list holds the hash of s.
func (n *Names) holdsHash(s string) bool {
	_, in := n.hashes[digest.Sum([]byte(s))]
	return in
}

// findHashed is whether text holds a name of the list by its hash: a run of
// one to MaxNameWords words, or a word written run together.
func (n *Names) findHashed(text string) bool {
	if len(n.hashes) == 0 {
		return false
	}
	ps, wholes := words(text)
	for i := range ps {
		var run strings.Builder
		for k := 0; k < MaxNameWords && i+k < len(ps); k++ {
			if k > 0 {
				run.WriteByte(' ')
			}
			run.WriteString(ps[i+k].word)
			if n.holdsHash(run.String()) {
				return true
			}
		}
	}
	for _, w := range wholes {
		if n.holdsHash(w.word) {
			return true
		}
	}
	return false
}

// addHash puts a hashed name in the list.
func (n *Names) addHash(line string) {
	b, err := hex.DecodeString(line)
	if err != nil || len(b) != digest.Size {
		return // isHashLine held it to 64 digits; nothing else gets here
	}
	if n.hashes == nil {
		n.hashes = map[[digest.Size]byte]struct{}{}
	}
	n.hashes[[digest.Size]byte(b)] = struct{}{}
}

// escaped is a run of backslashes and the letters of the escape after it, if
// any: one escape as Shown writes a character it cannot print, however many
// times what it wrote was shown again.
var escaped = regexp.MustCompile(`[\x5c]+(?:[abfnrtv]|x[0-9a-f]{2}|u[0-9a-f]{4}|U[0-9a-f]{8})?`)

// encoded is a byte written by its number after a %, and codes is a run of
// characters written by their numbers after a backslash, however many times
// it was quoted, with a space on each side if there is one.
var (
	encoded = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
	codes   = regexp.MustCompile(` ?(?:` + code + `)+ ?`)
	oneCode = regexp.MustCompile(code)
	// ends is a line end or a tab as quoting writes it.
	ends = regexp.MustCompile(`[\x5c]+[nrt]`)
	// slashed is more ways a sign is written.
	slashed = regexp.MustCompile(`[\x5c]+/|[\x5c]*(?:%2[fF]|&(?:amp;)?(?:#(?:0*47|[xX]0*2[fF])|sol);)`)
)

// An apostrophe as a POSIX shell's quoting writes it, the quote closed, the
// apostrophe after backslashes and the quote opened again; and what other
// quoting sets before a character or doubles.
var (
	apostrophe = regexp.MustCompile(`'[\x5c]+''`)
	caret      = regexp.MustCompile(`\^(.)`)
	quoteMark  = regexp.MustCompile(`[\x5c]+"`)
)

// requoted is text with each apostrophe of a quoted word as one, cmd's carets
// gone, a " without its backslashes, and a pair of PowerShell's quote marks or
// of backslashes as one.
func requoted(text string) string {
	out := caret.ReplaceAllString(apostrophe.ReplaceAllLiteralString(text, "'"), "$1")
	out = quoteMark.ReplaceAllLiteralString(out, `"`)
	for _, mark := range []string{"'", "‘", "’", "‚", "‛", `\`} {
		out = strings.ReplaceAll(out, mark+mark, mark)
	}
	return out
}

const code = `[\x5c]+(?:x([0-9A-Fa-f]{2})|u([0-9A-Fa-f]{4})|U([0-9A-Fa-f]{8}))`

// unseen is whether r shows nothing and ends no line and no column.
func unseen(r rune) bool {
	return model.Unshowable(r) && !strings.ContainsRune("\t\n\v\f\r\u0085\u2028\u2029", r)
}

// read is text as it shows: each apostrophe, byte and character so written in
// its place, and no sign that shows nothing. joined reads a run of codes that names only
// such signs with the spaces around it gone, as model.ShownApart writes them.
// Not joined, the spaces stay and \n, \r and \t are read too, as %q writes
// them. The codes \a, \b, \f and \v are not read: they begin ordinary folder
// names.
func read(text string, joined bool) string {
	out := apostrophe.ReplaceAllLiteralString(text, "'")
	out = encoded.ReplaceAllStringFunc(out, func(m string) string {
		b, err := hex.DecodeString(m[1:])
		if err != nil {
			return m
		}
		return string(b)
	})
	if !joined {
		out = ends.ReplaceAllStringFunc(out, func(m string) string {
			return map[byte]string{'n': "\n", 'r': "\r", 't': "\t"}[m[len(m)-1]]
		})
	}
	out = codes.ReplaceAllStringFunc(out, func(run string) string {
		apart := true
		shown := oneCode.ReplaceAllStringFunc(run, func(m string) string {
			g := oneCode.FindStringSubmatch(m)
			n, err := strconv.ParseInt(g[1]+g[2]+g[3], 16, 32)
			if err != nil {
				apart = false
				return m
			}
			apart = apart && unseen(rune(n))
			return string(rune(n))
		})
		if apart && joined {
			return strings.Trim(shown, " ")
		}
		return shown
	})
	out = strings.Map(func(r rune) rune {
		if unseen(r) {
			return -1
		}
		return r
	}, out)
	// after the codes, so a sign written by its own code is met; most texts
	// hold no such form, and are not walked for one
	if !holdsAny(out, "\x5c/", "%2f", "%2F", "&#", "&sol;", "&amp;#", "&amp;sol;") {
		return out
	}
	return slashed.ReplaceAllLiteralString(out, "/")
}

// holdsAny is whether text holds one of the parts.
func holdsAny(text string, parts ...string) bool {
	return slices.ContainsFunc(parts, func(p string) bool { return strings.Contains(text, p) })
}

// findRead is whether text holds a name only as it shows. given is
// what a name by its hash is looked for in, and cut is text with the names
// already hidden, so a name that stands plainly hides no more than itself.
func (n *Names) findRead(given, cut string) bool {
	if n.findShown(given, cut) {
		return true
	}
	// one more reading, of other quoting, apart from those two: there a pair
	// of quote marks as one would part a name with two apostrophes
	g, c := requoted(given), requoted(cut)
	return g != given && n.findHashed(g) || c != cut && n.Holds(c) || (g != given || c != cut) && n.findShown(g, c)
}

// findShown is findRead of the two readings of read.
func (n *Names) findShown(given, cut string) bool {
	// a text does not say which writer wrote it, so it is read both ways
	return slices.ContainsFunc([]bool{false, true}, func(joined bool) bool {
		g, c := read(given, joined), read(cut, joined)
		return g != given && n.findHashed(g) || c != cut && n.Holds(c)
	})
}

// findHashedEscaped is findHashed of text with each escape read as a space.
func (n *Names) findHashedEscaped(text string) bool {
	return strings.Contains(text, `\`) && n.findHashed(escaped.ReplaceAllLiteralString(text, " "))
}

// findEscaped is Find of text with each escape read as a space: an escape's
// letters and the word after it are otherwise one word, and a pattern's word
// boundary is not there. It is for what is said, never for what is judged,
// which the push scan reads as it is.
func (n *Names) findEscaped(text string) bool {
	return strings.Contains(text, `\`) && n.Holds(escaped.ReplaceAllLiteralString(text, " "))
}
