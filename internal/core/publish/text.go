package publish

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/wording"
)

// A rulebook's text is data: nothing in it may change the structure of a page.

// docsInline is s on one line of Markdown, with every mark that Markdown, HTML
// or a table would read escaped.
func docsInline(s string) string {
	return docsLineStart(docsEscape(docsOneLine(s)))
}

// docsOneLine is s with every run of spaces, line breaks and control characters
// as one space.
func docsOneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
}

// docsEscape escapes every mark that is read within a line.
func docsEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\`*_[]<>#|~&!{}$", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// docsLineStart escapes what would open a block at the start of a line: a list
// mark, a rule, a directive or a numbered item, and the module statements a
// host that reads MDX runs when it builds.
func docsLineStart(s string) string {
	// a backslash escapes no letter, so the first is a character reference
	if moduleStatement(s) {
		return fmt.Sprintf("&#x%x;", s[0]) + s[1:]
	}
	if s != "" && strings.ContainsRune("-+=:", rune(s[0])) {
		return "\\" + s
	}
	digits := len(s) - len(strings.TrimLeft(s, "0123456789"))
	if digits > 0 && digits < len(s) && (s[digits] == '.' || s[digits] == ')') {
		return s[:digits] + "\\" + s[digits:]
	}
	return s
}

// moduleStatement answers whether s begins with the word import or export, in
// text and in code alike. The word ends where no letter of any script and no
// digit 0 to 9 follows, so important and import1 are other words, and an
// underscore ends it: what is escaped for nothing is still read as it was.
func moduleStatement(s string) bool {
	rest, ok := strings.CutPrefix(s, "import")
	if !ok {
		rest, ok = strings.CutPrefix(s, "export")
	}
	if !ok || rest == "" {
		return ok
	}
	next := []rune(rest)[0]
	return !unicode.IsLetter(next) && (next < '0' || next > '9')
}

// docsFront is one line of front matter. A JSON string, or list of strings, is
// a YAML value that no text can end.
func docsFront(key string, values []string, list bool) string {
	lines := make([]string, len(values))
	for i, v := range values {
		lines[i] = docsOneLine(v)
	}
	var v any = strings.Join(lines, ", ")
	if list {
		v = docsValues(lines)
	}
	return key + ": " + ordered.JSON(v, -1) + "\n"
}

// docsValues is strings as the JSON writer takes them.
func docsValues(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// docsStanding is a rule's standing and marks as the store's view gave them.
type docsStanding struct {
	Word                            string
	Trial, Blocked, Unproven, Warns bool
}

// words is the standing's word with the word of each mark.
func (s docsStanding) words() []string {
	said := wording.Words()
	words := []string{said["standing."+s.Word]}
	for _, m := range s.marks() {
		words = append(words, said["mark."+m[1]])
	}
	return words
}

// marks are the marks the rule carries, each its symbol (spec 17.3) and the
// name its word goes by.
func (s docsStanding) marks() [][2]string {
	var out [][2]string
	if s.Trial {
		out = append(out, [2]string{"^", "trial"})
	}
	if s.Blocked {
		out = append(out, [2]string{"!", "blocked"})
	}
	if s.Unproven {
		out = append(out, [2]string{"*", "unproven"})
	}
	if s.Warns {
		out = append(out, [2]string{"%", "warns"})
	}
	return out
}

// shown is the symbols of spec 17.2 and 17.3 with the words beside them:
// nothing is told by colour, or by a symbol, alone.
func (s docsStanding) shown() string {
	symbols := []string{map[string]string{"proposed": "?", "enforced": "+", "reviewed": "~", "planned": "o", "advisory": "-", "retired": "x"}[s.Word]}
	said := wording.Words()
	words := s.words()
	line := words[0]
	for i, m := range s.marks() {
		symbols = append(symbols, m[0])
		line = strings.NewReplacer("{standing}", line, "{mark}", words[i+1]).Replace(said["standing.marked"])
	}
	// the symbols stand inside a line, so none of them opens a list
	return docsEscape(strings.Join(symbols, "") + " " + docsOneLine(line))
}
