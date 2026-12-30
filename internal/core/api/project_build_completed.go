package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// completedEntries is the entries of m's tool a project's build is given: taken
// from the book as a release takes its own, at m's targets alone, and left as
// link.Released leaves them with the places pinned names.
func completedEntries(ctx context.Context, installed port.Plugins, at model.Root, book model.Book, pinned map[string]any, m plugin.Tool) ([]link.Entry, error) {
	left, _, err := completedWith(ctx, installed, at, book, pinned, m)
	return left, err
}

// dropped is why a binding of the book is in no entry: the chain withholds it,
// or it waits for a place.
type dropped struct {
	chain model.Chain
	waits []link.Unnamed
}

// completedWith is completedEntries, and what it left out.
func completedWith(ctx context.Context, installed port.Plugins, at model.Root, book model.Book, pinned map[string]any, m plugin.Tool) ([]link.Entry, dropped, error) {
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return nil, dropped{}, err
	}
	told, chain, err := presetChain(ctx, port.Ports{Plugins: installed}, at, book)
	if err != nil {
		return nil, dropped{}, err
	}
	f.book = told
	left, done, err := f.released(chain, m)
	if err != nil {
		return nil, dropped{}, fmt.Errorf("the entries of %s could not be completed: %w", m.Tool, err)
	}
	return left, dropped{chain, done.Waits}, nil
}
