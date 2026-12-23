package audit

import (
	"bufio"
	"io"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// carried reads for a scan and notes, before each read, the most the scan has
// kept for the next piece.
type carried struct {
	in          io.Reader
	scan        *formScan
	most, reads int
}

func (c *carried) Read(p []byte) (int, error) {
	c.most, c.reads = max(c.most, len(c.scan.keep)), c.reads+1
	return c.in.Read(p)
}

// TestALongLineIsCountedInPiecesThatDoNotGrow: what one piece of a line leaves
// for the next stays small however long the line is, so each piece costs the
// same and a text's time grows with its size. The lines are openings and half
// words, an opening that waits through blanks, and bytes that begin no rune.
func TestALongLineIsCountedInPiecesThatDoNotGrow(t *testing.T) {
	t.Parallel()
	forms := compileForms([]Counting{{Forms: []model.CommentForm{
		{Kind: "a", Words: []string{"@ts-ignore"}, After: []string{"//", "/*"}, Between: BetweenStars, Files: []string{"*"}},
		{Kind: "b", Words: []string{"eslint-disable"}, After: []string{"//", "/*", "<!--"}, Between: BetweenNonLetter, Files: []string{"*"}},
		{Kind: "c", Words: []string{"noqa"}, After: []string{AfterLine, AfterAny}, AnyCase: true, Files: []string{"*"}},
	}}})
	const size = 2 << 20
	for name, text := range map[string]string{
		"openings and half words":   strings.Repeat("/* @ts-ignor // eslint-disabl <!-- ", size/35),
		"an opening, then blanks":   "/*" + strings.Repeat(" ", size),
		"bytes that begin no rune":  strings.Repeat("\x80", size),
		"one opening over and over": strings.Repeat("<!--", size/4),
	} {
		s := &formScan{file: "a", forms: forms, done: make([]int, len(forms)), line: 1, seen: map[string]map[int]bool{}, waits: map[[2]int]bool{}}
		watch := &carried{in: strings.NewReader(text), scan: s}
		if _, err := s.scan(bufio.NewReaderSize(watch, formPiece)); err != nil {
			t.Fatal(err)
		}
		// an opening cut in two is kept whole, so a little more than the overlap
		if most := formOverlap + 8; watch.reads < size/formPiece || watch.most > most {
			t.Errorf("%s: %d reads kept up to %d bytes, want %d reads or more and no more than %d bytes", name, watch.reads, watch.most, size/formPiece, most)
		}
	}
}
