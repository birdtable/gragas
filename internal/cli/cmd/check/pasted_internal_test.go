package check

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheLinesToPasteAreDrawnUnderTheTable: the row has the first line of the
// fix, and the rest is a block whose lines keep their breaks.
//
// Risk: a Taskfile drawn as one cell of escaped line breaks.
func TestTheLinesToPasteAreDrawnUnderTheTable(t *testing.T) {
	t.Parallel()
	found := []model.GateFinding{{Msg: "no tests member", Fix: "add the entry below\n- one\n  two"}}
	blocks := pasted(found)
	if len(blocks) != 3 {
		t.Fatalf("want a table, a note and the lines: %v", blocks)
	}
	table, ok := blocks[0].(model.Table)
	if !ok || table.Rows[0][2] != "no tests member Fix: add the entry below" {
		t.Errorf("the row = %v", blocks[0])
	}
	if copied, ok := blocks[2].(model.Copied); !ok || !slices.Equal(copied.Lines, []string{"- one", "  two"}) {
		t.Errorf("the lines = %v", blocks[2])
	}
	if found[0].Fix != "add the entry below\n- one\n  two" {
		t.Errorf("the finding was changed: %q", found[0].Fix)
	}
}
