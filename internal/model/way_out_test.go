package model_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheWayOutSaysItTakesTheBlockFromEveryTool: the words that name the
// setting none say what it does, to every tool and not one, and when to set it,
// and keep that a config that counts as code has no way. Risk: a tool that only
// has to fail gets a person told to take the block from all of them, as though
// from it alone.
// Planted: "runs a tool without the block" for the setting's reach (red).
func TestTheWayOutSaysItTakesTheBlockFromEveryTool(t *testing.T) {
	t.Parallel()
	for _, want := range []string{"sandbox set to none takes the block from every tool", "only where you trust them all", "that one has no way"} {
		if !strings.Contains(model.WithoutBlock, want) {
			t.Errorf("%q does not say %q", model.WithoutBlock, want)
		}
	}
	if !strings.HasSuffix(model.MayBeTheBlock, model.WithoutBlock) {
		t.Errorf("%q does not end in the way out", model.MayBeTheBlock)
	}
}
