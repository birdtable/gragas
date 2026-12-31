package format

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/hatch/namelist"
)

// Names is a list of names that rule text must not hold, such as the names of
// organisations, products, tools or people. The list is private: it is read
// from a file outside the repository and never committed. A rulebook's own
// terms are the allowance for a name its rules must use.
//
// It is the format context's own: contexts do not import one another
// (arch.ports.8). BadNames is its typed error,
// which names the line of a bad pattern.
type Names struct {
	patterns []name
	// hashed is the names written as the SHA-256 of their words (names_hash.go),
	// nil when the list holds none.
	hashed *namelist.List
	// unsure is the lines Unsure warns of.
	unsure []unsureLine
}

// BadNames is a names file with a pattern that does not compile, or one that
// is refused. It ends a
// run not ready: the check cannot say what it would have found. Its line says
// the line's number and nothing of Err, since regexp's error quotes the
// pattern, and the pattern is the private list itself.
type BadNames struct {
	Line int
	Err  error
}

var errEmptyName = errors.New("the pattern matches the empty text")

// Error says the line and no more, never the compiler's message, which quotes
// the pattern and so a piece of the private list.
func (e *BadNames) Error() string {
	if errors.Is(e.Err, errHashTail) {
		return fmt.Sprintf("line %d of the names file begins with 64 hexadecimal digits and holds more: a hashed name is those digits alone, and a letter count after them is not read, so write the line again without the count", e.Line)
	}
	if errors.Is(e.Err, errFlag) {
		return fmt.Sprintf("line %d of the names file sets a flag: take the flag out, since case is ignored in every line anyway", e.Line)
	}
	if errors.Is(e.Err, errBracket) {
		return fmt.Sprintf("line %d of the names file holds a bare [ inside a set: write \\[ for the character, or the letters themselves", e.Line)
	}
	if errors.Is(e.Err, errClose) {
		return fmt.Sprintf("line %d of the names file holds a ] that stands first in a set: write \\] for the character", e.Line)
	}
	if errors.Is(e.Err, errWord) {
		return fmt.Sprintf("line %d of the names file holds \\w or \\W in a set beside characters gragas can't be sure of with it: write the characters themselves, or a line for each", e.Line)
	}
	if errors.Is(e.Err, errDash) {
		return fmt.Sprintf("line %d of the names file holds an escaped - at the end of a range: write the - last in the set", e.Line)
	}
	if errors.Is(e.Err, errEmptyName) || errors.Is(e.Err, errUnread) {
		return fmt.Sprintf("line %d of the names file cannot be read", e.Line)
	}
	return fmt.Sprintf("line %d of the names file is not a pattern that compiles", e.Line)
}
func (e *BadNames) Unwrap() error { return e.Err }

// ParseNames reads a names file: a line of 64 hexadecimal digits is the hash
// of a name (names_hash.go), and one that only begins with 64 is refused; any
// other line is a regular expression (RE2 syntax), matched without regard to
// case. A blank line and a line that starts
// with # are skipped. A byte order mark that starts a line, the first or, as
// where two lists are joined, a later one, is no part of it.
func ParseNames(data []byte) (*Names, error) {
	n := &Names{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, len(data)+1)
	line := 0
	// hashed is the hash lines, each at its own number, and every other line blank.
	var hashed []string
	for sc.Scan() {
		line++
		hashed = append(hashed, "")
		raw := strings.TrimPrefix(sc.Text(), "\ufeff") // the mark some editors begin a file with
		text := strings.TrimSpace(raw)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if u := unsureIn(raw); u != (unsureLine{}) {
			u.line = line
			n.unsure = append(n.unsure, u)
		}
		if isHashLine(text) {
			hashed[line-1] = text
			continue
		}
		if hashStart.MatchString(text) {
			return nil, &BadNames{Line: line, Err: errHashTail}
		}
		p, err := compileName(text)
		if err != nil {
			return nil, &BadNames{Line: line, Err: err}
		}
		n.patterns = append(n.patterns, p)
	}
	list, err := namelist.Read([]byte(strings.Join(hashed, "\n")))
	if bad, ok := errors.AsType[*namelist.LineError](err); ok {
		return nil, &BadNames{Line: bad.Line, Err: fmt.Errorf("%w: %w", errUnread, bad)}
	}
	if err != nil && !errors.Is(err, namelist.ErrEmpty) { // a list of patterns alone holds no hash
		return nil, fmt.Errorf("read the hashed names: %w", err)
	}
	n.hashed = list
	return n, nil
}

// Find returns the first name of the list that text holds, or "".
func (n *Names) Find(text string) string {
	if n == nil {
		return ""
	}
	for _, p := range n.patterns {
		if at := p.spans(text); len(at) > 0 {
			return text[at[0][0]:at[0][1]]
		}
	}
	if n.findHashed(text) {
		return MaskedName
	}
	return ""
}

// Len is how many names the list holds: its patterns and its hash lines. A list
// of none can find nothing, which a gate that must not pass silently refuses.
func (n *Names) Len() int {
	if n == nil {
		return 0
	}
	return len(n.patterns) + n.hashed.Len()
}

// Unsure is the warning of the lines that hold a tab, or a space or sign that
// does not show, by the line's number and with nothing of the line: the first
// three one by one, then the count of the others.
func (n *Names) Unsure() []string {
	if n == nil {
		return nil
	}
	const single = 3
	var out []string
	for i, u := range n.unsure {
		if i == single {
			return append(out, fmt.Sprintf("such lines of the names file beside these three: %d", len(n.unsure)-single))
		}
		out = append(out, fmt.Sprintf(`line %d of the names file holds a tab, or a space or sign that does not show, and may not find its name: take it out, write a plain space, or, where the name is written with it, write %s`, u.line, u.instead()))
	}
	return out
}

// unsureLine is a line Unsure warns of: its number, and whether it holds such a
// sign that an escape of four digits can write, and one past U+FFFF.
type unsureLine struct {
	line        int
	short, long bool
}

// unsureIn is the kinds of such signs that text holds, with no number.
func unsureIn(text string) unsureLine {
	var u unsureLine
	for _, r := range text {
		if unsureSign(r) {
			u.short, u.long = u.short || r <= 0xFFFF, u.long || r > 0xFFFF
		}
	}
	return u
}

// instead is what a line may hold where such a sign stood. A sign past U+FFFF
// can't be written as \uXXXX. .{1,2} in its place finds the name, and any other
// one or two characters there too.
func (u unsureLine) instead() string {
	const short, long = `its escape, \uXXXX`, `.{1,2} in its place, which may find a little more`
	switch {
	case !u.long:
		return short
	case !u.short:
		return long
	}
	return short + ", or, for a sign past U+FFFF, " + long
}

// unsureSign is whether r is a tab, or a space or sign that does not show, the
// plain space aside.
func unsureSign(r rune) bool { return r != ' ' && (unicode.IsSpace(r) || model.Unshowable(r)) }

// ReadNames is ParseNames over a reader, for a caller that holds the file
// open and not its bytes.
func ReadNames(r io.Reader) (*Names, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read the names: %w", err)
	}
	return ParseNames(data)
}
