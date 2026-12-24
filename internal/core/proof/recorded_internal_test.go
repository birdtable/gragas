package proof

import "testing"

// TestARecordedItemNames holds an item's name to one row. Risk: the second row of a name is never read.
func TestARecordedItemNames(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, row := range itemRows() {
		if seen[row.name] {
			t.Errorf("%s stands twice", row.name)
		}
		seen[row.name] = true
	}
}
