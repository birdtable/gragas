package root

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAPresetToTakeOutAndAListThatDiffersAreBothTheNextStep: where the
// rulebook keeps no generated preset the next step names both, the file first.
// Risk: the apply for the list hiding the file left in the tree.
func TestAPresetToTakeOutAndAListThatDiffersAreBothTheNextStep(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		differ, unwanted, kept int
		word                   model.Word
		next                   string
	}{
		"neither":              {0, 0, 0, model.Done, ""},
		"a file":               {0, 1, 0, model.Findings, "take out each file named"},
		"a list":               {1, 0, 0, model.Findings, "gragas preset --apply"},
		"a file and list":      {1, 1, 0, model.Findings, "take out each file named, then gragas preset --apply"},
		"a kept list":          {1, 0, 1, model.Findings, "change each binding named above, then gragas preset --apply"},
		"a file and kept list": {1, 1, 1, model.Findings, "take out each file named, then change each binding named above, then gragas preset --apply"},
		"a kept and a plain":   {2, 0, 1, model.Findings, "gragas preset --apply"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := noneKeptEnding(c.differ, c.unwanted, c.kept, 2); got.word != c.word || got.next != c.next {
				t.Errorf("ends %q, next %q", got.word, got.next)
			}
		})
	}
}
