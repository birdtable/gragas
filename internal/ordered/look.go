package ordered

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// ErrOverLimit is the refusal of a document past one of the two limits. A check
// that can't read a file for this fails, and leaves no row in its place.
var ErrOverLimit = errors.New("a YAML document is past a limit")

// overLimit is ErrOverLimit saying which limit.
type overLimit string

func (o overLimit) Error() string      { return string(o) }
func (overLimit) Is(target error) bool { return target == ErrOverLimit }

func past(line, limit int, what string) error {
	return syntaxAt(line, "%w", overLimit(fmt.Sprintf("more than %d %s", limit, what)))
}

// maxTagLines is how many %TAG lines a document may hold.
const maxTagLines = 16

// look refuses a document with more than maxTagLines %TAG lines or more than
// maxDepth open levels: block levels by their columns and flow levels by their
// brackets. Nothing written in a block scalar, a quoted scalar, a continued
// plain scalar or a comment counts for either.
func look(data []byte) error { return lookWithin(data, maxDepth, maxTagLines) }

// lookWithin is look with the two limits as given.
func lookWithin(data []byte, levels, tagLines int) error {
	return (&looker{block: noBlock, plain: noBlock, levels: levels, tagLines: tagLines}).walk(data)
}

// walk reads data line by line.
func (l *looker) walk(data []byte) error {
	rest := bytes.TrimPrefix(data, []byte("\ufeff"))
	for n := 1; len(rest) > 0; n++ {
		var line string
		line, rest = cutLine(rest)
		if err := l.read(n, line); err != nil {
			return err
		}
	}
	return nil
}

// cutLine is the first line of b and what follows it, a line ending where the
// parser ends one.
func cutLine(b []byte) (string, []byte) {
	i := bytes.IndexAny(b, "\r\n\u0085\u2028\u2029")
	if i < 0 {
		return string(b), nil
	}
	rest := b[i:]
	switch {
	case bytes.HasPrefix(rest, []byte("\r\n")):
		return string(b[:i]), rest[2:]
	case rest[0] == '\r' || rest[0] == '\n':
		return string(b[:i]), rest[1:]
	case rest[0] == 0xc2: // U+0085
		return string(b[:i]), rest[2:]
	}
	return string(b[:i]), rest[3:]
}

// noBlock is the column of no scalar that runs on.
const noBlock = -2

// looker is what a line leaves open for the next one.
type looker struct {
	columns []int // the columns of the open block levels
	flow    int   // the open flow levels
	quote   byte  // the quote of an open quoted scalar, 0 for none
	block   int   // the column a block scalar is under
	plain   int   // the column a plain scalar is under
	tags    int
	runs    bool // a plain scalar in flow ran to the end of its line
	node    int  // the column the present node began at, -1 for none

	levels, tagLines int // the limits
	steps            int // the lines read, levels left and bytes walked
}

func (l *looker) read(n int, line string) error {
	l.steps++
	l.node = -1
	text := strings.TrimLeft(line, " ")
	col := len(line) - len(text)
	blank := strings.TrimLeft(text, "\t") == ""
	if l.block != noBlock {
		// a block scalar at the root is indented too, so --- and ... end it
		if blank || col > l.block && col > 0 {
			return nil
		}
		l.block = noBlock
	}
	i := col
	switch {
	case l.quote != 0:
		i = l.quoted(line, 0)
	case blank:
		return nil
	case strings.HasPrefix(strings.TrimLeft(text, "\t"), "#"):
		l.endPlain() // a comment ends a plain scalar
		return nil
	case col == 0 && (marks(line, "---") || marks(line, "...")):
		l.columns, l.flow, i = l.columns[:0], 0, 3
		l.endPlain()
	case col == 0 && l.flow == 0 && l.plain != -1 && strings.HasPrefix(line, "%"):
		return l.directive(n, line)
	case l.plain != noBlock && l.flow == 0 && col > l.plain:
		if strings.Contains(line, " #") || strings.Contains(line, "\t#") {
			l.endPlain()
		}
		return nil // a continued plain scalar opens no level
	case l.runs:
		// the text runs on: a quote here is a letter of it
		i = l.plainEnd(line, len(line)-len(strings.TrimLeft(line, " \t")))
		l.runs = i == len(line)
	case l.flow == 0:
		for len(l.columns) > 0 && l.columns[len(l.columns)-1] > col {
			l.columns = l.columns[:len(l.columns)-1]
			l.steps++
		}
		l.plain = noBlock
	}
	return l.tokens(n, line, i)
}

// directive reads a line that ends the document before it.
func (l *looker) directive(n int, line string) error {
	l.columns = l.columns[:0]
	l.endPlain()
	if !strings.HasPrefix(line, "%TAG") {
		return nil
	}
	if l.tags++; l.tags > l.tagLines {
		return past(n, l.tagLines, "%TAG lines")
	}
	return nil
}

func (l *looker) endPlain() { l.plain, l.runs = noBlock, false }

// tokens reads line from i, opening a level at each indicator of one.
func (l *looker) tokens(n int, line string, i int) error {
	for i < len(line) {
		l.steps++
		switch c := line[i]; {
		case c == ' ' || c == '\t':
			i++
		// in block a ':' that no blank follows begins a plain scalar
		case c == ':' && (l.flow > 0 || spaceAt(line, i+1)):
			l.value(i)
			i++
		case c == '#':
			l.endPlain()
			return nil
		case c == '[' || c == '{':
			l.begin(i)
			l.flow++
			i++
		case (c == ']' || c == '}' || c == ',') && l.flow > 0:
			l.close(c)
			i++
		// in flow a '?' is an indicator whatever follows it
		case (c == '-' || c == '?') && spaceAt(line, i+1) || c == '?' && l.flow > 0:
			l.indicator(i)
			i++
		case c == '&' || c == '*' || c == '!':
			l.begin(i)
			end := propertyEnd(line, i)
			l.steps += end - i
			i = end
		case (c == '|' || c == '>') && l.flow == 0:
			l.block = l.top()
			return nil
		default:
			i = l.scalar(line, i)
		}
		if len(l.columns)+l.flow > l.levels {
			return past(n, l.levels, "open levels")
		}
	}
	return nil
}

// begin keeps the column of the node that begins at i. A mapping's level opens
// there, at the first property, scalar or bracket of its key.
func (l *looker) begin(i int) {
	if l.flow == 0 && l.node < 0 {
		l.node = i
	}
}

// value opens the level of the mapping whose ':' is at i.
func (l *looker) value(i int) {
	if l.flow == 0 && l.node >= 0 {
		i, l.node = l.node, -1
	}
	l.open(i)
}

// indicator opens the level of the '-' or '?' at i, and what follows it is a
// new node.
func (l *looker) indicator(i int) {
	l.open(i)
	if l.flow == 0 {
		l.node = -1
	}
}

// scalar reads the scalar at i.
func (l *looker) scalar(line string, i int) int {
	l.begin(i)
	var end int
	if c := line[i]; c == '"' || c == '\'' {
		l.quote = c
		end = l.quoted(line, i+1)
	} else {
		end = l.plainEnd(line, i)
	}
	after := end
	for after < len(line) && (line[after] == ' ' || line[after] == '\t') {
		after++
		l.steps++
	}
	switch {
	case l.flow > 0:
		l.runs = line[i] != '"' && line[i] != '\'' && end == len(line)
	case after < len(line) && line[after] == ':': // a key, whose level its ':' opens
	case line[i] != '"' && line[i] != '\'':
		l.plain = l.top()
	}
	return end
}

// plainEnd is where the plain scalar at i ends on its line.
func (l *looker) plainEnd(line string, i int) int {
	for ; i < len(line); i++ {
		l.steps++
		switch c := line[i]; {
		case c == ':' && spaceAt(line, i+1):
			return i
		case c == '#' && i > 0 && (line[i-1] == ' ' || line[i-1] == '\t'):
			return i
		case l.flow > 0 && strings.IndexByte(",[]{}", c) >= 0:
			return i
		}
	}
	return i
}

// quoted is where the open quoted scalar ends, read from i.
func (l *looker) quoted(line string, i int) int {
	for ; i < len(line); i++ {
		l.steps++
		switch {
		case l.quote == '"' && line[i] == '\\':
			i++
		case line[i] != l.quote:
		case l.quote == '\'' && i+1 < len(line) && line[i+1] == '\'':
			i++
		default:
			l.quote = 0
			return i + 1
		}
	}
	return len(line)
}

func (l *looker) open(col int) {
	if l.flow == 0 && col > l.top() {
		l.columns = append(l.columns, col)
	}
}

// top is the column of the innermost block level, -1 for none.
func (l *looker) top() int {
	if len(l.columns) == 0 {
		return -1
	}
	return l.columns[len(l.columns)-1]
}

func marks(line, mark string) bool { return strings.HasPrefix(line, mark) && spaceAt(line, len(mark)) }

func spaceAt(line string, i int) bool { return i >= len(line) || line[i] == ' ' || line[i] == '\t' }

func wordEnd(line string, i int) int {
	for i < len(line) && line[i] != ' ' && line[i] != '\t' {
		i++
	}
	return i
}

// close ends the flow level a ']' or a '}' closes.
func (l *looker) close(c byte) {
	if c != ',' {
		l.flow--
	}
}

// propertyEnd is where the anchor, alias or tag at i ends.
func propertyEnd(line string, i int) int {
	if line[i] == '!' {
		return wordEnd(line, i)
	}
	return nameEnd(line, i+1)
}

// nameEnd is where the name of an anchor or an alias ends.
func nameEnd(line string, i int) int {
	for i < len(line) && strings.IndexByte("_-0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", line[i]) >= 0 {
		i++
	}
	return i
}
