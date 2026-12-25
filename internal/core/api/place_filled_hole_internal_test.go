package coreapi

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABuildIsNeverGivenAHole. Risk: a plugin reads a null as
// nothing to ban and the built file holds less than the rule.
func TestABuildIsNeverGivenAHole(t *testing.T) {
	t.Parallel()
	var asked []plugin.BuildEntry
	hole := model.Binding{Key: "k", Options: map[string]any{"deny": []any{nil}}}
	_, err := completedPreset(context.Background(), nil, release.Fetched{}, model.Book{}, buildKept{asked: &asked}, []link.Entry{{Binding: hole}})
	if err == nil || !strings.Contains(err.Error(), "null in its options") || len(asked) != 0 {
		t.Errorf("%v, the plugin was asked for %+v; want a refusal before it", err, asked)
	}
}
