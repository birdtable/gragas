package explain

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheProjectsWordsAreMarked: a rule the project words says so and prints
// the rulebook's after. Planted failure: the project's sentence passes for the
// rulebook's.
func TestTheProjectsWordsAreMarked(t *testing.T) {
	t.Parallel()
	got := fmt.Sprintf("%+v", ruleBlocks(&model.RuleText{
		Rule: "go.a.1", Status: "active", Statement: "Keep it.",
		Rulebook: &model.RulebookWords{Statement: "Hold it."},
	}))
	for _, want := range []string{"Keep it. [this project's words]", "The rulebook says:", "Hold it."} {
		if !strings.Contains(got, want) {
			t.Errorf("explain lacks %q: %s", want, got)
		}
	}
}
