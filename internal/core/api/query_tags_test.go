package coreapi

import (
	"context"
	"io/fs"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// oneSign is a rulebook whose only table is one sign.
type oneSign struct{ port.Rulebook }

func (oneSign) Select(context.Context, string, ...any) (model.StoreRows, error) {
	return model.StoreRows{Columns: []string{"dimension_id", "tag_id", "pattern", "name"}, Rows: [][]any{{"language", "language.go", "**/go.mod", ""}}}, nil
}

type noManifest struct{ port.Tree }

func (noManifest) Stat(model.Root, string) (model.Entry, error) {
	return model.Entry{}, fs.ErrNotExist
}

// TestAQueryCountsNoRulesWhereNoTagIsSeen: the rulebook has a sign and the
// asked file does not show it, so nothing further is loaded to count rules by.
// The ports hold nothing to load a rulebook with, so a load fails the test.
// Planted failure: the rules are counted before a tag is found.
func TestAQueryCountsNoRulesWhereNoTagIsSeen(t *testing.T) {
	t.Parallel()
	notes, err := unchosenNotes(t.Context(), port.Ports{Tree: noManifest{}}, unchosen{
		l: project.Loaded{Folder: "."}, rb: oneSign{}, files: []string{"readme.md"}, say: func(s string) string { return s },
	})
	if err != nil || len(notes) != 0 {
		t.Errorf("unchosenNotes = %q, %v; want nothing", notes, err)
	}
}
