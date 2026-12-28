package publish

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/markdown"
)

// A section's body is Markdown a rulebook wrote, and a docs host may run what
// it reads there. So the body is written anew from its tree: only what this
// file writes can stand on the page, and every other character is escaped.
// Code a host would run, should it see the code end elsewhere, keeps no live
// character either: only a fence at the top of the body holds such code as it
// is.

// anchorOf is the anchor a heading of a page gets after those in taken: its
// slug, numbered as the docs hosts number an equal one.
func anchorOf(heading string, taken map[string]int) string {
	return markdown.Unique(markdown.Slug(heading), taken)
}

// bodyWriter writes a body; own holds the anchors of the page's own headings.
type bodyWriter struct{ own map[string]int }

// write is src as the Markdown of a page, "" for an empty text.
func (w bodyWriter) write(src string) string {
	// a docs host ends a line at a lone CR, which the parser here does not
	src = strings.ReplaceAll(strings.ReplaceAll(src, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, n := range markdown.Tree([]byte(src)).Children {
		var s string
		if n.Kind == markdown.CodeNode {
			// no block holds it, so every host sees where its fence ends
			s = codeBlock(n.Info, n.Text)
		} else {
			s = w.block(n)
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, "\n\n")
}

func (w bodyWriter) blocks(nodes []markdown.Node, between string) string {
	var out []string
	for _, n := range nodes {
		if s := w.block(n); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, between)
}

func (w bodyWriter) block(n markdown.Node) string {
	switch n.Kind {
	case markdown.HeadingNode:
		return w.heading(n)
	case markdown.ParagraphNode:
		lines := strings.Split(w.inline(n.Children, false), "\n")
		for i, l := range lines {
			lines[i] = docsLineStart(strings.TrimLeft(l, " \t"))
		}
		return strings.Join(lines, "\n")
	case markdown.ListNode:
		return w.list(n)
	case markdown.QuoteNode:
		return prefixed(w.blocks(n.Children, "\n\n"), "> ", "> ")
	case markdown.CodeNode:
		if live(n.Text) {
			return preOpen + codeText(strings.TrimSuffix(n.Text, "\n")) + preClose
		}
		return codeBlock(n.Info, n.Text)
	case markdown.BreakNode:
		return "***"
	case markdown.TableNode:
		return w.table(n)
	case markdown.DocumentNode, markdown.ItemNode, markdown.RowNode, markdown.CellNode, markdown.TextNode,
		markdown.SoftBreakNode, markdown.HardBreakNode, markdown.CodeSpanNode, markdown.EmphasisNode,
		markdown.LinkNode, markdown.ImageNode, markdown.RawNode:
		// these stand inside a block, never for one
	}
	return ""
}

// heading keeps a heading below the page's own. One that a host would give
// the anchor of a heading of the page, or that names its own anchor, is
// written as a strong line instead.
func (w bodyWriter) heading(n markdown.Node) string {
	text := strings.ReplaceAll(w.inline(n.Children, false), "\n", " ")
	plain := plainText(n.Children)
	switch {
	case text == "":
		return ""
	case w.own[markdown.Slug(plain)] > 0 || strings.Contains(plain, "{#"):
		return "**" + text + "**"
	}
	return strings.Repeat("#", max(n.Level, 3)) + " " + text
}

func plainText(nodes []markdown.Node) string {
	var b strings.Builder
	for _, n := range nodes {
		b.WriteString(n.Text)
		b.WriteString(plainText(n.Children))
	}
	return b.String()
}

// largestNumber is the largest a list's mark may be: a host takes nine digits.
const largestNumber = 999999999

func (w bodyWriter) list(n markdown.Node) string {
	between := "\n\n"
	if n.Tight {
		between = "\n"
	}
	start := min(n.Level, largestNumber+1-len(n.Children))
	items := make([]string, len(n.Children))
	for i, item := range n.Children {
		mark := "- "
		if n.Ordered {
			mark = strconv.Itoa(start+i) + ". "
		}
		items[i] = prefixed(w.item(item.Children, between), mark, strings.Repeat(" ", len(mark)))
	}
	return strings.Join(items, between)
}

// item is the blocks of a list's item. A blank line stands between them, or a
// host may read a line as part of the block above it. In a tight list only a
// list that can interrupt a paragraph, one that begins with words and at 1 if
// numbered, follows on the next line, and never after a table, which would
// take it for one more row.
func (w bodyWriter) item(nodes []markdown.Node, between string) string {
	var b strings.Builder
	var above markdown.NodeKind
	for _, n := range nodes {
		s := w.block(n)
		if s == "" {
			continue
		}
		interrupts := n.Kind == markdown.ListNode && (strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "1. "))
		switch {
		case b.Len() == 0:
		case interrupts && above != markdown.TableNode:
			b.WriteString(between)
		default:
			b.WriteString("\n\n")
		}
		b.WriteString(s)
		above = n.Kind
	}
	return b.String()
}

// prefixed puts first before the first line of s and rest before the others.
func prefixed(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		p := rest
		if i == 0 {
			p = first
		}
		lines[i] = strings.TrimRight(p+lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func (w bodyWriter) table(n markdown.Node) string {
	marks := map[string]string{"left": ":---", "right": "---:", "center": ":---:", "": "---"}
	var out []string
	for i, row := range n.Children {
		cells := make([]string, len(row.Children))
		for j, c := range row.Children {
			cells[j] = strings.ReplaceAll(w.inline(c.Children, true), "\n", " ")
		}
		out = append(out, "| "+strings.Join(cells, " | ")+" |")
		if i == 0 {
			under := make([]string, len(n.Align))
			for j, a := range n.Align {
				under[j] = marks[a]
			}
			out = append(out, "| "+strings.Join(under, " | ")+" |")
		}
	}
	return strings.Join(out, "\n")
}

func (w bodyWriter) inline(nodes []markdown.Node, cell bool) string {
	var b, text strings.Builder
	// the pieces of a run of text are one text, so no word is seen in halves
	flush := func() {
		b.WriteString(bodyText(text.String()))
		text.Reset()
	}
	// two runs of backticks that touch are one, which would end a code span
	// elsewhere than it was written to
	add := func(s string) {
		if strings.HasPrefix(s, "`") && strings.HasSuffix(b.String(), "`") {
			b.WriteByte(' ')
		}
		b.WriteString(s)
	}
	for _, n := range nodes {
		if n.Kind == markdown.TextNode {
			text.WriteString(n.Text)
			continue
		}
		flush()
		switch n.Kind {
		case markdown.SoftBreakNode:
			b.WriteString("\n")
		case markdown.HardBreakNode:
			b.WriteString("\\\n")
		case markdown.CodeSpanNode:
			add(codeSpan(n.Text, cell))
		case markdown.EmphasisNode:
			mark := strings.Repeat("*", n.Level)
			b.WriteString(mark + w.inline(n.Children, cell) + mark)
		case markdown.LinkNode:
			add(link("[", w.inline(n.Children, cell), n.Dest))
		case markdown.ImageNode:
			add(link("![", w.inline(n.Children, cell), n.Dest))
		case markdown.RawNode:
			// HTML is shown as the characters it is
			lines := strings.Split(strings.TrimRight(n.Text, "\n"), "\n")
			for i, l := range lines {
				lines[i] = bodyText(l)
			}
			b.WriteString(strings.Join(lines, "\n"))
		case markdown.DocumentNode, markdown.HeadingNode, markdown.ParagraphNode, markdown.ListNode,
			markdown.ItemNode, markdown.QuoteNode, markdown.CodeNode, markdown.BreakNode, markdown.TableNode,
			markdown.RowNode, markdown.CellNode, markdown.TextNode:
			// a block stands in no line, and a text is gathered above
		}
	}
	flush()
	return b.String()
}

// bodyText is a text of a body: "<", "{" and "}" as character references,
// every other mark escaped, and no character that would begin a line.
func bodyText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsControl(r) || r == '\u2028' || r == '\u2029':
			b.WriteByte(' ')
		case r == '<':
			b.WriteString("&#x3c;")
		case r == '{':
			b.WriteString("&#x7b;")
		case r == '}':
			b.WriteString("&#x7d;")
		default:
			if strings.ContainsRune("\\`*_[]>#|~&!$", r) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// longestRun is the longest run of mark in s.
func longestRun(s string, mark rune) int {
	longest, run := 0, 0
	for _, r := range s {
		if r != mark {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// The only tags a body is written with.
const (
	codeOpen  = "<code>"
	codeClose = "</code>"
	preOpen   = "<pre><code>"
	preClose  = "</code></pre>"
)

// codeMarks are the marks of a quote or a list a line of code begins with.
var codeMarks = regexp.MustCompile(`^(?:[ \t]|> ?|[-*] |\d+\. )*`)

// live is whether a host would run code it did not see as code.
func live(code string) bool {
	if strings.ContainsAny(code, "<{}") {
		return true
	}
	for line := range strings.SplitSeq(code, "\n") {
		if moduleStatement(line[len(codeMarks.FindString(line)):]) {
			return true
		}
	}
	return false
}

// codeText is code on one line for a host to show between the tags: letters,
// digits and single spaces as they are, and every other character as a
// reference, so that no mark is left to read.
func codeText(code string) string {
	first := -1 // the letter that would begin a module's line
	if rest := strings.TrimLeft(code, " "); moduleStatement(rest) {
		first = len(code) - len(rest)
	}
	var b strings.Builder
	last := rune(0)
	for i, r := range code {
		switch {
		case i != first && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case r == ' ' && last != ' ' && last != '\n':
			b.WriteByte(' ')
		default:
			b.WriteString("&#" + strconv.Itoa(int(r)) + ";")
		}
		last = r
	}
	return b.String()
}

func codeSpan(code string, cell bool) string {
	if code == "" {
		return ""
	}
	if live(code) {
		return codeOpen + codeText(code) + codeClose
	}
	if cell && strings.Contains(code, `\|`) {
		// no escape keeps this pipe in its cell, so the code goes out as text
		return bodyText(code)
	}
	fence := strings.Repeat("`", longestRun(code, '`')+1)
	spaced := strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.TrimSpace(code) != ""
	if spaced || strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") {
		code = " " + code + " "
	}
	if cell {
		code = strings.ReplaceAll(code, "|", `\|`)
	}
	return fence + code + fence
}

var codeLanguage = regexp.MustCompile(`^[A-Za-z0-9+#.-]+$`)

// codeBlock writes code between tildes, more of them than any run inside.
// Tildes, because a host unwraps a fence of backticks that is marked as its
// own language even inside code; that language is not written either.
func codeBlock(language, code string) string {
	if !codeLanguage.MatchString(language) || strings.EqualFold(language, "mdx-code-block") {
		language = ""
	}
	fence := strings.Repeat("~", max(3, longestRun(code, '~')+1))
	if code != "" && !strings.HasSuffix(code, "\n") {
		code += "\n"
	}
	return fence + language + "\n" + code + fence
}

var scheme = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*):`)

// linked is whether a body's target stays one. The export copies no file, so a
// link goes to a web or mail address or to an anchor of its page, and an image
// to a web address: any other could only miss, or have a docs host read a file
// of the machine that builds.
func linked(image bool, dest string) bool {
	schemes := []string{"http", "https", "mailto"}
	if image {
		schemes = schemes[:2]
	} else if strings.HasPrefix(dest, "#") {
		return true
	}
	m := scheme.FindStringSubmatch(dest)
	return m != nil && slices.Contains(schemes, strings.ToLower(m[1]))
}

// link writes a link or an image, or its words alone where the target may not
// stay one.
func link(open, label, dest string) string {
	if !linked(open == "![", dest) {
		return label
	}
	const plain = "-._~:/?#@!$*+,;=%"
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(dest) {
		switch {
		case c == '&':
			b.WriteString("&amp;")
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(plain, c) >= 0:
			b.WriteByte(c)
		default:
			b.WriteString("%" + string(hex[c>>4]) + string(hex[c&15]))
		}
	}
	return open + label + "](" + b.String() + ")"
}
