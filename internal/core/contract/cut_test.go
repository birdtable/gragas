package contract_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
)

// TestAMessageHoldsNoPartOfACutWord: a text too long for its message ends
// between two words.
//
// Risk: a message holds a part of a word that was cut.
func TestAMessageHoldsNoPartOfACutWord(t *testing.T) {
	t.Parallel()
	first := strings.Repeat("x", 58)
	if got, want := contract.Clip(first+" "+strings.Repeat("y", 20)), first+"..."; got != want {
		t.Errorf("Clip = %q, want %q", got, want)
	}
}
