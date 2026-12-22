package link_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
)

// TestATextFieldIsHeldAtItsCapAndOneOver holds link's text cap at its
// edge: a publisher of 256 bytes reads, one of 257 is refused for its size.
// Risk: a cap that is off by one lets in a field a listing cannot hold, or
// refuses one at the limit. boundary: maxText.
func TestATextFieldIsHeldAtItsCapAndOneOver(t *testing.T) {
	t.Parallel()
	s := checkerSchema(t)
	read := func(n int) []link.Refusal {
		doc := strings.Replace(ownDecl, "publisher: alex", "publisher: "+strings.Repeat("a", n), 1)
		_, found := link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", []byte(doc))
		var size []link.Refusal
		for _, f := range found {
			if f.Check == link.CheckSize {
				size = append(size, f)
			}
		}
		return size
	}
	if got := read(256); len(got) != 0 {
		t.Errorf("a publisher of 256 bytes is refused for its size: %+v", got)
	}
	if got := read(257); len(got) != 1 {
		t.Errorf("a publisher of 257 bytes: %d size refusals, want 1: %+v", len(got), got)
	}
}

// TestRefusalsAreKeptToTheirCap holds that a document with more problems than
// the cap names the cap's worth and no more, and one with fewer names each.
// Risk: a hostile document makes the reader hold an unbounded list.
// boundary: maxRefusals.
func TestRefusalsAreKeptToTheirCap(t *testing.T) {
	t.Parallel()
	s := checkerSchema(t)
	count := func(extra int) int {
		var b strings.Builder
		b.WriteString(ownDecl)
		for i := range extra {
			fmt.Fprintf(&b, "stray%d: x\n", i)
		}
		_, found := link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", []byte(b.String()))
		return len(found)
	}
	if got := count(3); got != 3 {
		t.Fatalf("three unknown keys give %d refusals, want 3", got)
	}
	if got := count(20); got != 20 {
		t.Errorf("twenty unknown keys give %d refusals, want 20", got)
	}
	if got := count(21); got != 20 {
		t.Errorf("twenty-one unknown keys give %d refusals, want the cap, 20", got)
	}
	if got := count(60); got != 20 {
		t.Errorf("sixty unknown keys give %d refusals, want the cap, 20", got)
	}
}
