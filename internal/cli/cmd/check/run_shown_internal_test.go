package check

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestALineThatRunsAToolIsDrawnWhole: the lines under the run with the rules
// only reported are pasted into a shell, so the block that draws them breaks
// none of them, and each keeps the indent of a line of a list.
//
// Risk: a wrapped line pasted as its first half.
func TestALineThatRunsAToolIsDrawnWhole(t *testing.T) {
	t.Parallel()
	blocks := projectLead(model.ProjectCheck{RunShown: []string{"lint: lint run --config a.yml"}})
	at := slices.IndexFunc(blocks, func(b model.Block) bool {
		h, ok := b.(model.Heading)
		return ok && h.Text == "Run with the rules only reported"
	})
	if at < 0 || at+1 >= len(blocks) {
		t.Fatalf("no lines to run: %v", blocks)
	}
	got, ok := blocks[at+1].(model.Copied)
	if !ok || !got.Whole || !slices.Equal(got.Lines, []string{"  lint: lint run --config a.yml"}) {
		t.Errorf("the lines are drawn as %#v", blocks[at+1])
	}
}
