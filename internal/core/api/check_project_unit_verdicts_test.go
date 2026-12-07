package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAFileIsJudgedByTheDeepestUnitThatHoldsIt: the unit of a file is the
// deepest whose folder holds it, and its kinds decide: an exemption by kind
// lifts the rule, a kind the rule's scope does not name leaves it out, and a
// file of no unit or a rule the book does not hold is judged; the kinds of
// the units are each kind once, in order.
// Planted failure: the shallowest unit decides, a folder prefix of another
// name ("lib/termx" for "lib/term") holds the file, or an exemption reads as
// out of scope.
func TestAFileIsJudgedByTheDeepestUnitThatHoldsIt(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{
		ID:         "arch.ports.25",
		Scope:      &model.RuleScope{Kinds: []string{"platform-library"}},
		Exemptions: []model.Exemption{{Kinds: []string{"generated"}, Reason: "made by a tool"}},
	}}}
	units := []unit{
		{dir: "", scope: project.Scope{Parts: []string{"arch"}, Kinds: []string{"platform-library"}}},
		{dir: "lib/term", scope: project.Scope{Parts: []string{"arch"}, Kinds: []string{"cli"}}},
		{dir: "lib/gen", scope: project.Scope{Parts: []string{"arch"}, Kinds: []string{"platform-library", "generated"}}},
	}
	of := unitVerdicts(book, units)
	for _, c := range []struct {
		rule, file string
		want       audit.Unit
	}{
		{"arch.ports.25", "lib/io/io_linux.go", audit.UnitJudged},
		{"arch.ports.25", "lib/termx/size_linux.go", audit.UnitJudged},
		{"arch.ports.25", "lib/term/size_linux.go", audit.UnitOutside},
		{"arch.ports.25", "lib/gen/x_windows.go", audit.UnitLifted},
		{"arch.ports.99", "lib/term/size_linux.go", audit.UnitJudged},
	} {
		if got := of(c.rule, c.file); got != c.want {
			t.Errorf("%s in %s: got %v, want %v", c.rule, c.file, got, c.want)
		}
	}
	if got := unitVerdicts(book, nil)("arch.ports.25", "lib/term/size_linux.go"); got != audit.UnitJudged {
		t.Errorf("a file of no unit: got %v, want judged", got)
	}
	if got, want := unitKinds(units), []string{"platform-library", "cli", "generated"}; !slices.Equal(got, want) {
		t.Errorf("unitKinds = %v, want %v", got, want)
	}
}
