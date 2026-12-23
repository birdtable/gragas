package project

import (
	"strings"
	"testing"
)

// TestALineIsReadUpToMaxOpen (boundary: maxOpen): a line with maxOpen ( and {
// is one to read, and one more makes it none. Risk: a line of a workflow that
// drives the reader into itself without end.
func TestALineIsReadUpToMaxOpen(t *testing.T) {
	t.Parallel()
	if unfit(strings.Repeat("(", maxOpen)) {
		t.Errorf("a line of %d ( is refused", maxOpen)
	}
	if !unfit(strings.Repeat("(", maxOpen) + "{") {
		t.Errorf("a line of %d ( and { is read", maxOpen+1)
	}
}
