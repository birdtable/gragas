package release

import "testing"

// TestAFileNamedJSONIsNotReadAsYAML: rulebook.json and a release's rule map
// are refused where only a YAML reader would take them.
// Risk: a second form of the file that other readers of it can't open.
func TestAFileNamedJSONIsNotReadAsYAML(t *testing.T) {
	t.Parallel()
	if _, err := rulebookOf([]byte("contract: 1\n")); err == nil {
		t.Error("rulebook.json written as YAML was read")
	}
	if _, err := ReadRuleMap([]byte("format: 1\n")); err == nil {
		t.Error("a rule map written as YAML was read")
	}
}
