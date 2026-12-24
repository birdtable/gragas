package explain

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestExplainNamesTheProjectsOwnCheck: a rule the project's own check holds
// is never said to be enforced by no tool, nor to be proved; an entry that
// holds nothing says why and keeps the plain sentence. An entry that asks for
// no recorded run where its rule is shown by one says whose word it is.
func TestExplainNamesTheProjectsOwnCheck(t *testing.T) {
	t.Parallel()
	const none = "no tool enforces this rule: it is read and followed"
	wired := model.HeldRow{Rule: "go.errors.1", Command: "make errors", File: ".husky/pre-push", State: model.HeldIsWired}
	missing := model.HeldRow{Rule: "go.errors.1", Command: "make errors", File: ".husky/pre-push", State: model.HeldIsMissing, Why: "there is no .husky/pre-push"}
	notes := func(rows ...model.HeldRow) []string {
		var out []string
		for _, b := range ruleBlocks(&model.RuleText{Rule: "go.errors.1", Status: "active", ProjectChecks: rows, NoPair: "none listed"}) {
			if n, ok := b.(model.Note); ok {
				out = append(out, n.Text)
			}
		}
		return out
	}
	if got, want := notes(wired), []string{"held by the project's own check: make errors; gragas does not run it or prove it", "no example: none listed"}; !slices.Equal(got, want) {
		t.Errorf("wired: notes = %q, want %q", got, want)
	}
	alone := wired
	alone.WordAlone = true
	if got, want := notes(alone), []string{"held by the project's own check: make errors; gragas does not run it or prove it; the entry asks for no recorded run, so the project's word alone holds the rule", "no example: none listed"}; !slices.Equal(got, want) {
		t.Errorf("with no run asked for: notes = %q, want %q", got, want)
	}
	if got, want := notes(missing), []string{"not held by the project's own check: there is no .husky/pre-push", none, "no example: none listed"}; !slices.Equal(got, want) {
		t.Errorf("missing: notes = %q, want %q", got, want)
	}
	if got := holders(model.PathRule{Rule: "go.errors.1", ProjectChecks: []model.HeldRow{wired}}); got != "the project's own check" {
		t.Errorf("cell = %q", got)
	}
	if got := holders(model.PathRule{Rule: "go.errors.1", ProjectChecks: []model.HeldRow{missing}}); got != "no tool" {
		t.Errorf("cell of an entry that holds nothing = %q", got)
	}
}
