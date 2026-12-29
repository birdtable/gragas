package coreapi

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// indexFiles is the files of the index, its links too: the submodules its
// listing marks are no files.
func indexFiles(ctx context.Context, h port.History, root model.Root) ([]model.Entry, error) {
	entries, err := h.Files(ctx, root, "")
	return slices.DeleteFunc(entries, func(e model.Entry) bool { return e.Submodule }), err
}
