package audit_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestAMessageHoldsNoPartOfACutWord: a text too long for its message ends
// between two words.
//
// Risk: a message holds a part of a word that was cut.
func TestAMessageHoldsNoPartOfACutWord(t *testing.T) {
	t.Parallel()
	first := strings.Repeat("x", 51)
	if got, want := audit.Short(first+" "+strings.Repeat("y", 20)), first+"..."; got != want {
		t.Errorf("Short = %q, want %q", got, want)
	}
}
