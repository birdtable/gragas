package ordered

import (
	"strings"
	"testing"
)

// TestLookWalksAByteTwiceAtMost bounds what look alone costs over the
// shapes that make it work most, at the length FuzzLook reads. It counts
// steps, not time.
// Risk: a part of a line is read again for each part before it.
func TestLookWalksAByteTwiceAtMost(t *testing.T) {
	t.Parallel()
	// each line and each level left is a step of its own beside the bytes
	const size, most = 4096, 2*4096 + 16
	fill := func(head, unit string) string {
		return (head + strings.Repeat(unit, size))[:size]
	}
	var stair strings.Builder
	for i := 0; stair.Len() < size; i++ {
		stair.WriteString(strings.Repeat(" ", i%40) + "k:\n")
	}
	for name, doc := range map[string]string{
		"one long word":                      fill("a: ", "w"),
		"one long quoted text":               fill(`a: "`, "w"),
		"escapes in a quoted text":           fill(`a: "`, `\"`),
		"a word, then blanks":                fill("a: w", " "),
		"a quoted text, then blanks":         fill(`a: ""`, " "),
		"short words in one line":            fill("a: [", "w, "),
		"short words with no blank between":  fill("a: [", "w,"),
		"marks in a list in one line":        fill("a: [", "? "),
		"colons no blank follows":            fill("a: ", ":w"),
		"names before one value":             fill("a: ", "&x "),
		"lists opened and shut in turn":      fill("a: [", "[],"),
		"a word that runs on over lines":     fill("a: [w\n", " w\n"),
		"a quoted text that runs over lines": fill("a: \"\n", "w\n"),
		"one line after another":             fill("", "\n"),
		"levels opened and left in turn":     stair.String()[:size],
	} {
		l := &looker{block: noBlock, plain: noBlock, levels: maxDepth, tagLines: maxTagLines}
		if err := l.walk([]byte(doc)); err != nil {
			t.Errorf("%s: %v, want the whole document read", name, err)
		}
		if l.steps > most {
			t.Errorf("%s: %d steps over %d bytes, want at most %d", name, l.steps, size, most)
		}
	}
}
