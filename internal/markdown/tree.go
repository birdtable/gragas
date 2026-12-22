package markdown

import (
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// NodeKind is what a node of a text's tree is.
type NodeKind int

// The kinds of a node. Raw is HTML, in a block or a line, as the text has it.
const (
	DocumentNode NodeKind = iota
	HeadingNode
	ParagraphNode
	ListNode
	ItemNode
	QuoteNode
	CodeNode
	BreakNode // a thematic break
	TableNode
	RowNode // the first row of a table is its head
	CellNode
	TextNode
	SoftBreakNode
	HardBreakNode
	CodeSpanNode
	EmphasisNode
	LinkNode
	ImageNode
	RawNode
)

// Node is one construct of a text. What a node does not have is empty.
type Node struct {
	Kind     NodeKind
	Text     string // a text's characters, escapes and references read; a code's and a raw's as written
	Info     string // a code block's language
	Level    int    // a heading's, an emphasis's (1 or 2), an ordered list's first number
	Ordered  bool
	Tight    bool
	Align    []string // a table's columns: "left", "right", "center" or ""
	Dest     string   // a link's or an image's target, escapes and references read
	Children []Node
}

// Tree reads src into its constructs, tables among them. What is code is
// decided here: the text of a code node or a code span is all of it, and
// nothing outside them is code. A fence that never closes runs to the end.
func Tree(src []byte) Node {
	parser := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser()
	root := parser.Parse(text.NewReader(src))
	return Node{Kind: DocumentNode, Children: children(root, src)}
}

func children(n ast.Node, src []byte) []Node {
	var out []Node
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		out = append(out, node(c, src)...)
	}
	return out
}

// node is what n adds to its parent: one node, or a text and the break after it.
func node(n ast.Node, src []byte) []Node {
	one := func(kind NodeKind) []Node { return []Node{{Kind: kind, Children: children(n, src)}} }
	switch n := n.(type) {
	case *ast.Heading:
		return []Node{{Kind: HeadingNode, Level: n.Level, Children: children(n, src)}}
	case *ast.Paragraph, *ast.TextBlock:
		return one(ParagraphNode)
	case *ast.List:
		return []Node{{Kind: ListNode, Ordered: n.IsOrdered(), Level: n.Start, Tight: n.IsTight, Children: children(n, src)}}
	case *ast.ListItem:
		return one(ItemNode)
	case *ast.Blockquote:
		return one(QuoteNode)
	case *ast.FencedCodeBlock:
		return []Node{{Kind: CodeNode, Info: string(n.Language(src)), Text: lines(n, src)}}
	case *ast.CodeBlock:
		return []Node{{Kind: CodeNode, Text: lines(n, src)}}
	case *ast.ThematicBreak:
		return one(BreakNode)
	case *ast.HTMLBlock:
		raw := lines(n, src)
		if n.HasClosure() {
			raw += string(n.ClosureLine.Value(src))
		}
		return []Node{{Kind: ParagraphNode, Children: []Node{{Kind: RawNode, Text: raw}}}}
	case *ast.LinkReferenceDefinition:
		return nil // each link that uses it holds its target
	case *extast.Table:
		align := make([]string, len(n.Alignments))
		for i, a := range n.Alignments {
			if a != extast.AlignNone {
				align[i] = a.String()
			}
		}
		return []Node{{Kind: TableNode, Align: align, Children: children(n, src)}}
	case *extast.TableHeader, *extast.TableRow:
		return one(RowNode)
	case *extast.TableCell:
		return one(CellNode)
	}
	return inline(n, src)
}

func inline(n ast.Node, src []byte) []Node {
	switch n := n.(type) {
	case *ast.Text:
		value := string(n.Segment.Value(src))
		if !n.IsRaw() {
			value = read(value)
		}
		out := []Node{{Kind: TextNode, Text: value}}
		switch {
		case n.HardLineBreak():
			out = append(out, Node{Kind: HardBreakNode})
		case n.SoftLineBreak():
			out = append(out, Node{Kind: SoftBreakNode})
		}
		return out
	case *ast.String:
		return []Node{{Kind: TextNode, Text: string(n.Value)}}
	case *ast.CodeSpan:
		var b strings.Builder
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				b.Write(t.Segment.Value(src))
			}
		}
		return []Node{{Kind: CodeSpanNode, Text: strings.ReplaceAll(b.String(), "\n", " ")}}
	case *ast.Emphasis:
		return []Node{{Kind: EmphasisNode, Level: n.Level, Children: children(n, src)}}
	case *ast.Link:
		return []Node{{Kind: LinkNode, Dest: read(string(n.Destination)), Children: children(n, src)}}
	case *ast.Image:
		return []Node{{Kind: ImageNode, Dest: read(string(n.Destination)), Children: children(n, src)}}
	case *ast.AutoLink:
		dest := string(n.URL(src))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(dest), "mailto:") {
			dest = "mailto:" + dest
		}
		return []Node{{Kind: LinkNode, Dest: dest, Children: []Node{{Kind: TextNode, Text: string(n.Label(src))}}}}
	case *ast.RawHTML:
		var b strings.Builder
		for i := range n.Segments.Len() {
			segment := n.Segments.At(i)
			b.Write(segment.Value(src))
		}
		return []Node{{Kind: RawNode, Text: b.String()}}
	}
	// a construct this parser was not set up for keeps its words
	return children(n, src)
}

func lines(n ast.Node, src []byte) string {
	var b strings.Builder
	for i := range n.Lines().Len() {
		segment := n.Lines().At(i)
		b.Write(segment.Value(src))
	}
	return b.String()
}

// read is s with its backslash escapes and character references read, as a
// renderer reads them: an escaped "&" begins no reference.
func read(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && util.IsPunct(s[i+1]):
			i++
		case s[i] == '&':
			if end := strings.IndexByte(s[i:], ';'); end > 0 && end < 40 {
				ref := []byte(s[i : i+end+1])
				b.Write(util.ResolveEntityNames(util.ResolveNumericReferences(ref)))
				i += end
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
