package model_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestALineOfChangeIsSaidEscapedAndCut: the words of a line are the
// project's, so what no screen shows is escaped and a long one is cut at a
// whole character.
// Planted failure: a word is said as it is.
func TestALineOfChangeIsSaidEscapedAndCut(t *testing.T) {
	t.Parallel()
	said := model.RuleDifference{Value: "lint a to " + strings.Repeat("é", 150), Path: ".", Reason: "a\u202eb\nc"}.ChangeSaid()
	if strings.ContainsAny(said, "\u202e\n") {
		t.Errorf("not escaped: %q", said)
	}
	if !strings.HasPrefix(said, "changed lint a to é") || !strings.Contains(said, "é... in . because ") || len(said) > 300 {
		t.Errorf("not cut: %d bytes %q", len(said), said)
	}
}
