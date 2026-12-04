package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// lintA is lint-a's binding of key at the source target, at severity sev.
func lintA(key, sev string) model.Binding {
	return model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: key, Value: true, Severity: model.Severity(sev)}
}

// boundBook is a book of go.errors.1, active, holding bs in that order.
func boundBook(bs ...model.Binding) model.Book {
	return model.Book{Rules: []model.Rule{{ID: "go.errors.1", Statement: "Wrap an error.", Strength: model.Must,
		Status: model.Active, Origin: model.Authored, Bindings: bs}}}
}

// TestAMergeOfTwoSidesBindingOneRuleIsTheirUnion: the merge base binds
// wrap-errors; ours binds two keys more, theirs rebinds wrap-errors to a
// warning. A merge that holds the union passes in either order of the list.
// The rest are refused, each naming the binding and its command: a merge
// that changes a binding neither side touched, one that drops a side's
// change, both sides rebinding one binding otherwise, and one side
// unbinding what the other rebinds.
// Planted failure: bindings held as one value per rule, as before, refuse
// the union; a key that leaves out the target or the tool lets two bindings
// of one key pass as one.
func TestAMergeOfTwoSidesBindingOneRuleIsTheirUnion(t *testing.T) {
	t.Parallel()
	wrap, warned, nil1, once := lintA("wrap-errors", "error"), lintA("wrap-errors", "warning"), lintA("no-nil", "error"), lintA("log-once", "error")
	base := boundBook(wrap)
	ours := boundBook(wrap, nil1, once)
	theirs := boundBook(warned)
	for _, c := range []struct {
		name         string
		ours, theirs model.Book
		merged       model.Book
		why, command string
	}{
		{name: "the union", ours: ours, theirs: theirs, merged: boundBook(warned, nil1, once)},
		{name: "the union in the other order", ours: ours, theirs: theirs, merged: boundBook(once, nil1, warned)},
		{name: "a binding neither side touched", ours: ours, theirs: theirs,
			merged: boundBook(warned, nil1, once, model.Binding{Tool: "lint-b", Target: model.TargetSource, Key: "wrap-errors", Severity: "error"}),
			why:    "neither side's history records it", command: "gragas bind go.errors.1"},
		{name: "their rebind dropped", ours: ours, theirs: theirs, merged: boundBook(wrap, nil1, once),
			why: "the other side's history leaves it at", command: "gragas rebind go.errors.1"},
		{name: "our bind dropped", ours: ours, theirs: theirs, merged: boundBook(warned, once),
			why: "HEAD holds", command: "gragas bind go.errors.1"},
		{name: "both rebind one binding otherwise", ours: boundBook(lintA("wrap-errors", "info")), theirs: theirs, merged: boundBook(warned),
			why: "both sides change binding lint-a source wrap-errors of rule:go.errors.1", command: "gragas rebind go.errors.1"},
		{name: "one unbinds what the other rebinds", ours: boundBook(), theirs: theirs, merged: boundBook(warned),
			why: "both sides change binding lint-a source wrap-errors", command: "gragas rebind go.errors.1"},
		{name: "one binding held twice", ours: ours, theirs: boundBook(wrap, once), merged: boundBook(wrap, nil1, once, once),
			why: "the other side's history leaves it at", command: "gragas bind go.errors.1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := &staged{ctx: t.Context(), n: theStaged(), before: c.ours, after: c.merged}
			g, why, _, err := s.mergedFields(model.Guard{}, base, c.theirs)
			if err != nil {
				t.Fatal(err)
			}
			if c.why == "" {
				if why != "" {
					t.Errorf("refused: %s, %+v", why, g.Changes)
				}
				return
			}
			if !strings.Contains(why, c.why) || len(g.Changes) != 1 {
				t.Fatalf("refused %q, %+v, want a reason with %q", why, g.Changes, c.why)
			}
			if got := g.Changes[0]; !strings.HasPrefix(got.Field, "binding ") || got.Command != c.command {
				t.Errorf("the change named is %+v, want a binding's with %q", got, c.command)
			}
		})
	}
}
