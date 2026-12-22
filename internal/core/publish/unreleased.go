package publish

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// unreleasedMark is the line a page of a rulebook's working files carries.
const unreleasedMark = "*Unreleased: made from the rulebook's working files.*\n"

// MarkUnreleased puts the mark on every page, below its front matter and its
// title. An include file takes none: the page that shows it has its own. Nor
// does a handbook chapter, which is the program's text.
func MarkUnreleased(pages []model.DocsPage) {
	for i, p := range pages {
		if !strings.HasSuffix(p.Path, ".md") || strings.HasPrefix(p.Path, "blocks/") || strings.HasPrefix(p.Path, "handbook/") || p.Path == markdownNavFile {
			continue
		}
		pages[i].Data = marked(p.Data)
	}
}

func marked(data []byte) []byte {
	text, at := string(data), 0
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if front, _, ok := strings.Cut(rest, "\n---\n"); ok {
			at = len("---\n") + len(front) + len("\n---\n")
		}
	}
	// the title stays first: a host takes a page's name from it
	title := strings.TrimLeft(text[at:], "\n")
	if line, _, ok := strings.Cut(title, "\n"); ok && strings.HasPrefix(line, "# ") {
		at = len(text) - len(title) + len(line) + 1
	}
	out := text[:at]
	if at > 0 {
		out += "\n"
	}
	out += unreleasedMark
	if rest := text[at:]; rest != "" && !strings.HasPrefix(rest, "\n") {
		out += "\n"
	}
	return []byte(out + text[at:])
}
