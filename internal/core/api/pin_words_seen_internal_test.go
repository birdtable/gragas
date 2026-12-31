package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARulesWordsAreSaid: each word of a rule the project replaces is a line
// of its differences, and an agent reads the project's sentence in place of
// the statement, marked. Planted failures: a field goes unsaid, or the
// rulebook's statement stays beside the project's.
func TestARulesWordsAreSaid(t *testing.T) {
	t.Parallel()
	k := model.PinChange{Rule: "go.a.1", Sentence: "Keep it.", ReasonText: "Why.", Examples: &model.PinExamples{Good: "g.go", Bad: "b.go"}, Reason: "r"}
	var got []string
	for _, d := range wordDifferences(k, holdsFrom{mask: asIs}) {
		got = append(got, d.ChangeSaid())
	}
	want := []string{"changed sentence to Keep it. in . because r", "changed reasoning to Why. in . because r", "changed examples to g.go and b.go in . because r"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the words are said as %q, want %q", got, want)
	}
	said := AgentSaid{Words: map[string]string{"go.a.1": "Keep it."}, Changed: map[string]string{"go.a.1": "changed x to 5"}}
	if got := said.statement("go.a.1", "Hold it."); got != "Keep it. [this project's words] [this project: changed x to 5]" {
		t.Errorf("the statement reads %q", got)
	}
	if got := said.statement("go.b.1", "Hold it."); got != "Hold it." {
		t.Errorf("a rule with no words reads %q", got)
	}
}
