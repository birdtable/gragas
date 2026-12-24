package pinned

import "testing"

// FuzzStatedLine: whatever a line of a rule file holds, a line that is taken
// states a rule with an id.
func FuzzStatedLine(f *testing.F) {
	f.Add([]byte(`{"id":"go.errors.1","status":"active","strength":"must"}`))
	f.Fuzz(func(t *testing.T, line []byte) {
		rule, err := statedLine(line)
		if err == nil && rule.ID == "" {
			t.Errorf("a line with no id is taken: %q", line)
		}
	})
}
