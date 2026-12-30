package term_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/term"
)

// TestAWrappedHeadingIsDrawnWhole: a column title wider than its column at 40
// columns wraps onto lines under it, every word kept and no line wider than
// the screen, on a pipe and on a colour terminal. Planted failure: a title cut
// to one line ends "what it holds, and what i…" and loses "is wrong".
func TestAWrappedHeadingIsDrawnWhole(t *testing.T) {
	t.Parallel() // each draw is a session of its own (look.go draw)
	const title = "what it holds, and what is wrong"
	cols := []term.Column{{Title: "check", Priority: 9}, {Title: "result", Priority: 9}, {Title: title, Priority: 9}}
	rows := [][]string{{"manifest", "ok", "the plugin's name and contract"}}
	for name, rich := range map[string]bool{"a pipe": false, "a terminal": true} {
		got := ansi.ReplaceAllString(term.Look{Rich: rich, Width: 40}.Table(cols, rows), "")
		head, _, found := strings.Cut(got, "manifest")
		if !found {
			t.Fatalf("%s: the row is not drawn:\n%s", name, got)
		}
		for l := range strings.SplitSeq(got, "\n") {
			if n := len([]rune(l)); n > 40 {
				t.Errorf("%s: a line is %d columns wide: %q", name, n, l)
			}
		}
		// the first title line holds the other two titles before the long one
		words := strings.Join(strings.Fields(strings.ReplaceAll(head, "─", "")), " ")
		if want := "check result " + title; words != want {
			t.Errorf("%s: the headings read %q, want %q:\n%s", name, words, want, got)
		}
	}
}
