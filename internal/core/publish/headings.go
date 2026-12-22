package publish

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/markdown"
	"github.com/birdtable/gragas/internal/model"
)

// pageHeading is one heading of a written page and the anchor the docs host
// gives it.
type pageHeading struct {
	level  int
	anchor string
}

// headings are the headings of a page as written, in its order, an equal one
// numbered as the hosts number it.
func headings(data []byte) []pageHeading {
	// the front matter is not Markdown: its last line would read as a heading
	text := string(data)
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if _, body, closed := strings.Cut(rest, "\n---\n"); closed {
			text = body
		}
	}
	var out []pageHeading
	taken := map[string]bool{}
	var walk func(markdown.Node)
	walk = func(n markdown.Node) {
		if n.Kind == markdown.HeadingNode {
			out = append(out, pageHeading{level: n.Level, anchor: anchorOf(strings.TrimSpace(nodeText(n)), taken)})
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(markdown.Tree([]byte(text)))
	return out
}

// nodeText is the characters n shows; a tag shows none.
func nodeText(n markdown.Node) string {
	if n.Kind == markdown.RawNode {
		return ""
	}
	var b strings.Builder
	b.WriteString(n.Text)
	for _, c := range n.Children {
		b.WriteString(nodeText(c))
	}
	return b.String()
}

// The most the manifest's schema takes of a page's anchors, and of one
// anchor's characters.
const (
	mostAnchors = 10000
	longestName = 4096
)

func tooLong(anchor string) bool { return len([]rune(anchor)) > longestName }

// anchorsOf are the anchors the manifest lists of a page: a heading of no
// letter or digit has none to link to, and one too long to list is left out.
// Over the most, the page's anchors are not said at all.
func anchorsOf(data []byte) []string {
	out, _ := listed(data)
	return out
}

func listed(data []byte) (anchors []string, said bool) {
	for _, h := range headings(data) {
		if h.anchor != "" && !tooLong(h.anchor) {
			anchors = append(anchors, h.anchor)
		}
	}
	if len(anchors) > mostAnchors {
		return nil, false
	}
	return anchors, true
}

// MovedAnchors are a finding for each anchor a page of the last export had and
// pages, this export's, does not hold, and one for a page with anchors that is
// gone altogether. A page whose anchors the last manifest does not say, or this
// export cannot, has none: they are not known.
func MovedAnchors(last model.RenderingManifest, pages []model.DocsPage) []Finding {
	now, unsaid := map[string][]string{}, map[string]bool{}
	for _, p := range pages {
		now[p.Path] = p.Rendering.Anchors
		if p.Rendering.Anchors == nil {
			_, said := listed(p.Data)
			unsaid[p.Path] = !said
		}
	}
	var bad []Finding
	for _, old := range last.Renderings {
		if len(old.Anchors) == 0 {
			continue
		}
		has, held := now[old.Path]
		if held && has == nil && unsaid[old.Path] {
			continue
		}
		if !held {
			bad = append(bad, Finding{Entity: old.Path, File: old.Path, Msg: "the page of the last export is gone, and its anchors with it"})
			continue
		}
		for _, a := range old.Anchors {
			if !slices.Contains(has, a) {
				bad = append(bad, Finding{Entity: old.Path, File: old.Path,
					Msg: "the anchor #" + a + " of the last export is gone; the page's anchors are now: " + anchorList(has)})
			}
		}
	}
	return bad
}

func anchorList(anchors []string) string {
	if len(anchors) == 0 {
		return "none"
	}
	return "#" + strings.Join(anchors, ", #")
}
