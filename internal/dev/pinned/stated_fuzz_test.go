package pinned

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// FuzzStatedLine: whatever a line of a rule file holds, a line that is taken
// states a rule with an id, a known status and strength, and no scope.
func FuzzStatedLine(f *testing.F) {
	f.Add([]byte(`{"id":"go.errors.1","status":"active","strength":"must"}`))
	f.Fuzz(func(t *testing.T, line []byte) {
		rule, err := statedLine(line)
		if err != nil {
			return
		}
		if rule.ID == "" || !slices.Contains(model.Statuses(), rule.Status) || !slices.Contains(model.Strengths(), rule.Strength) || rule.Scope != nil {
			t.Errorf("a line that states no rule is taken: %q", line)
		}
	})
}
