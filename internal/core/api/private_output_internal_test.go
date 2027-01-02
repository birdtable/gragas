package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a tool's output, which may quote a private rule's example or
// setting, is said where the pin does not say private.
func TestNoOutputOfAToolIsSaidOfAHeldRule(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Held: true, Bindings: []model.Binding{{Tool: "standin"}}}}}
	if !heldTool(book, "standin") || heldTool(book, "other") {
		t.Error("the held tool is standin alone")
	}
	const said = "lint exit status 3: MARKERWORD"
	if got := toolSaid(book, "standin", "standin failed: ", said); strings.Contains(got, "MARKERWORD") || !strings.HasPrefix(got, "standin failed: its output is not shown") {
		t.Errorf("said %q", got)
	}
	if got := toolSaid(book, "other", "other failed: ", said); got != "other failed: "+said {
		t.Errorf("said %q of a tool that holds no such setting", got)
	}
	jobs := []proof.Job{{Tool: "standin", Cases: []proof.Case{{Rule: "a.b.1", Binding: book.Rules[0].Bindings[0]}}}}
	at := proof.BindingText(book.Rules[0].Bindings[0].Ref("a.b.1"))
	faults := faultsHeld(verifyFaults{byBinding: map[string]string{at: "MARKERWORD"}, byTool: map[string]string{askKey("standin", ""): "MARKERWORD"}}, book.Rules, jobs)
	if said := faults.byBinding[at] + faults.byTool[askKey("standin", "")]; strings.Contains(said, "MARKERWORD") {
		t.Errorf("faults say %q", said)
	}
}
