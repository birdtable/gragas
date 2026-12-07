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

// TestAFileHasTheKindsOfTheDeepestUnitThatHoldsIt: what a slot spares is
// read against the kinds of the file's own unit, not of any unit.
// Planted failure: a file has the kinds of every unit, of the shallowest one,
// or of a unit whose folder only prefixes its path.
func TestAFileHasTheKindsOfTheDeepestUnitThatHoldsIt(t *testing.T) {
	t.Parallel()
	units := []unit{
		{dir: "", scope: project.Scope{Kinds: []string{"cli"}}},
		{dir: "pkg/sysx", scope: project.Scope{Kinds: []string{"platform-library"}}},
	}
	at := unitKindsAt(units)
	for file, want := range map[string][]string{
		"internal/report/size.go":      {"cli"},
		"pkg/sysx/internal/raw/raw.go": {"platform-library"},
		"pkg/sysxy/x.go":               {"cli"},
	} {
		if got := at(file); !slices.Equal(got, want) {
			t.Errorf("kinds at %s = %v, want %v", file, got, want)
		}
	}
	if got := unitKindsAt(nil)("pkg/sysx/x.go"); got != nil {
		t.Errorf("a file of no unit has kinds %v", got)
	}
}

// TestABindingNoReaderOfItsToolTakesIsARow: a tool with an os-files reader
// alone leaves its os-boundary binding unread, and that binding is a
// not-checked row naming the key and the rule, never dropped; a binding the
// reader takes is no row, and a tool with no reader is one row as before.
// Planted failure: a binding of a tool that has a source is dropped when no
// source takes it, or a taken binding is reported too.
func TestABindingNoReaderOfItsToolTakesIsARow(t *testing.T) {
	t.Parallel()
	sources := []audit.Source{{Tool: "g", Kind: audit.KindOSFiles}}
	bs := []audit.Binding{
		{Rule: "arch.ports.24", Tool: "g", Key: audit.KindOSFiles},
		{Rule: "arch.ports.25", Tool: "g", Key: audit.KindOSBoundary},
		{Rule: "go.style.1", Tool: "h", Key: "k"},
	}
	rows := unjudgedTools(bs, sources, "no reader")
	var msgs []string
	for _, r := range rows {
		msgs = append(msgs, r.Msg)
	}
	want := []string{"h: no reader", "g: no reader of the tool holds the key " + audit.KindOSBoundary + ", so arch.ports.25 was not checked"}
	if !slices.Equal(msgs, want) {
		t.Errorf("unjudgedTools = %q, want %q", msgs, want)
	}
}
