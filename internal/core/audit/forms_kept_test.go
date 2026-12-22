package audit_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestWhatIsKeptOfALongLineIsBounded: however many pieces of bytes that begin
// no rune a line has, the next one is read with a few hundred bytes of them.
// Planted failure: a cut that walks back to a rune's first byte with no bound.
func TestWhatIsKeptOfALongLineIsBounded(t *testing.T) {
	t.Parallel()
	tools := []audit.Counting{{Forms: []model.CommentForm{{Kind: "k", Words: []string{"word"}, After: []string{audit.AfterAny}, Files: []string{"*"}}}}}
	piece := strings.Repeat("\x80", 64<<10)
	if got := audit.KeptAfter(tools, "a.raw", piece, 4); got > 256+3 {
		t.Errorf("%d bytes are kept, want at most 259", got)
	}
}
