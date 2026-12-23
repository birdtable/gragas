package git

import (
	"strings"
	"testing"
)

// TestAWrongObjectNameIsSaidWhole: an object name of either length with one
// wrong character is said whole.
// Risk: a person can't tell which object is meant.
func TestAWrongObjectNameIsSaidWhole(t *testing.T) {
	t.Parallel()
	for _, digits := range []int{40, 64} {
		name := strings.Repeat("a", digits-1) + "g"
		if _, err := parseOID(name); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%d digits: want %q in: %v", digits, name, err)
		}
	}
}
