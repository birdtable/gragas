package explain

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheLinesOfABaseAreShown: the lines of a rule on its base are notes under
// it, in the rulebook's folder and in a project, and a rule left out is
// answered in the sentence.
// Risk: the answer holds the lines and no screen says them.
func TestTheLinesOfABaseAreShown(t *testing.T) {
	t.Parallel()
	lines := []string{"comes from the rulebook company", "middle changed lint-a key from 1 to 2"}
	notes := func(blocks []model.Block) []string {
		var out []string
		for _, b := range blocks {
			if n, ok := b.(model.Note); ok {
				out = append(out, n.Text)
			}
		}
		return out
	}
	holds := func(got []string) bool { return slices.Contains(got, lines[0]) && slices.Contains(got, lines[1]) }
	if got := notes(lead(model.Explained{Rules: []model.ExplainedRule{{Rule: "go.errors.1", Base: lines}}})); !holds(got) {
		t.Errorf("the rulebook's notes = %q", got)
	}
	if got := notes(projectLead(model.ProjectExplained{Subject: model.SubjectRule, Base: lines})); !holds(got) {
		t.Errorf("the project's notes = %q", got)
	}
	const left = "go.errors.2 was left out by middle because ours differs"
	if got := said(model.Explained{LeftOut: []string{left}}); got != left {
		t.Errorf("said %q, want %q", got, left)
	}
	if got := notes(lead(model.Explained{Rules: []model.ExplainedRule{{Rule: "go.errors.1"}}, LeftOut: []string{left}})); !slices.Contains(got, left) {
		t.Errorf("beside a rule the notes = %q", got)
	}
	got := projectSaid(model.ProjectExplained{Asked: "go.errors.2", Subject: model.SubjectRule, Release: "0.9.0", LeftOut: "left out by middle"})
	if !strings.HasPrefix(got, "go.errors.2: left out by middle, ") {
		t.Errorf("the project said %q", got)
	}
}
