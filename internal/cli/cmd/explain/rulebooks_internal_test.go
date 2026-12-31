package explain

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARuleOfAPinOfSeveralIsExplainedWithItsRulebooks: the note above its
// bindings names each. Risk: a shared rule is read as one rulebook's.
func TestARuleOfAPinOfSeveralIsExplainedWithItsRulebooks(t *testing.T) {
	t.Parallel()
	got := before(model.ExplainedRule{Rule: "std.errors.1", Rulebooks: []string{"first", "second"}})
	if len(got) != 1 || got[0] != (model.Note{Text: "from first and second"}) {
		t.Errorf("before = %v", got)
	}
}
