package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// ownBytes is a tree whose every file reads as the rulebook's own.
type ownBytes struct{ port.Tree }

func (ownBytes) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	return []byte("own"), nil
}

// TestAComposedFileOverTheBoundIsRefused: a file of the base and the rulebook
// together that is over a read's bound is refused by name, as one on disk is,
// though the rulebook's own file is under it.
// Risk: the rulebook is judged by its own lines alone and the base's are gone.
func TestAComposedFileOverTheBoundIsRefused(t *testing.T) {
	t.Parallel()
	over := overlaid{Tree: ownBytes{}, root: "/book", files: map[string][]byte{"rules.jsonl": []byte("base and own")}}
	data, err := over.ReadWithin("/book", "rules.jsonl", 5, port.SoleName)
	if !errors.Is(err, pluginbundle.ErrOverBound) || !strings.Contains(err.Error(), "rules.jsonl") {
		t.Errorf("a composed file over the bound: %q, %v", data, err)
	}
	if data, err := over.ReadWithin("/book", "rules.jsonl", 12, port.SoleName); err != nil || string(data) != "base and own" {
		t.Errorf("a composed file at the bound: %q, %v", data, err)
	}
	if data, err := over.ReadWithin("/book", "owners.jsonl", 5, port.SoleName); err != nil || string(data) != "own" {
		t.Errorf("a file the base holds nothing of: %q, %v", data, err)
	}
}
