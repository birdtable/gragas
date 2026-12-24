package coreapi

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheProjectsMergeIsNeverGivenAHole. Risk: a plugin reads a null as
// nothing to ban and the merged file holds less than the rule.
func TestTheProjectsMergeIsNeverGivenAHole(t *testing.T) {
	t.Parallel()
	var asked []plugin.PresetEntry
	hole := model.Binding{Key: "k", Options: map[string]any{"deny": []any{nil}}}
	_, err := completedPreset(context.Background(), mergeKept{asked: &asked},
		map[string][]byte{"standin.json": []byte("{}\n")}, []link.Entry{{Binding: hole}})
	if err == nil || !strings.Contains(err.Error(), "null in its options") || len(asked) != 0 {
		t.Errorf("%v, the plugin was asked for %+v; want a refusal before it", err, asked)
	}
}
