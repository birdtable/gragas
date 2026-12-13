package link_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestATextFieldIsReadAtItsCapAndRefusedOneOver: a declaration whose publisher
// is 256 bytes, the cap of a text field, is read, and one of 257 is refused
// with a size finding naming the cap. Planted failure: the cap read as under,
// or not at all. boundary: maxText.
func TestATextFieldIsReadAtItsCapAndRefusedOneOver(t *testing.T) {
	t.Parallel()
	const maxText = 256 // link.maxText, which an external test cannot name
	s := checkerSchema(t)
	decl := func(n int) []byte {
		return []byte(strings.Replace(ownDecl, "publisher: alex", "publisher: "+strings.Repeat("x", n), 1))
	}
	got, refused := link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", decl(maxText))
	if len(refused) > 0 || len(got.Publisher) != maxText {
		t.Errorf("a publisher of the cap: read %d bytes, refused %v", len(got.Publisher), strs(refused))
	}
	got, refused = link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", decl(maxText+1))
	if len(refused) == 0 || refused[0].Check != link.CheckSize || got != (model.Checker{}) {
		t.Errorf("a publisher one byte over the cap: read %+v, refused %v", got, strs(refused))
	}
}

// TestRefusalsAreKeptToTheirCap: a declaration with as many unknown keys as
// the cap of refusals is refused that many times, and one with one more is
// refused no more. Planted failure: the list grows past the cap, or stops one
// short. boundary: maxRefusals.
func TestRefusalsAreKeptToTheirCap(t *testing.T) {
	t.Parallel()
	const maxRefusals = 20 // link.maxRefusals, which an external test cannot name
	s := checkerSchema(t)
	with := func(n int) []byte {
		var b strings.Builder
		b.WriteString(ownDecl)
		for i := range n {
			fmt.Fprintf(&b, "extra%d: x\n", i)
		}
		return []byte(b.String())
	}
	_, atCap := link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", with(maxRefusals))
	_, over := link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", with(maxRefusals+1))
	_, far := link.ReadDeclaration(s, "checkers/own-plugin/checker.yaml", with(3*maxRefusals))
	if len(atCap) != maxRefusals || len(over) != maxRefusals || len(far) != maxRefusals {
		t.Errorf("refusals at the cap, one over and far over: %d, %d, %d; want %d each\n%v", len(atCap), len(over), len(far), maxRefusals, strs(far))
	}
}
