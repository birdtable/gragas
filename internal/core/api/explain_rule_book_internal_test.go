package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleOfABookWithAColonIsReadFromThatBook: a rulebook's name may hold a
// ":", so a rule's name is cut at its last.
//
// Risk: the pair of that book's rule is looked for in the first release, and
// none is shown.
func TestARuleOfABookWithAColonIsReadFromThatBook(t *testing.T) {
	t.Parallel()
	r := &projectRead{l: project.Loaded{Pin: model.Pin{Rulebook: "base", More: []model.PinEntry{{Rulebook: "a:b"}}}}}
	of, local := r.releaseWriting("a:b:std.errors.4")
	if of.l.Pin.Rulebook != "a:b" || local != "std.errors.4" {
		t.Errorf("a:b:std.errors.4 is read as %s of %s", local, of.l.Pin.Rulebook)
	}
}
