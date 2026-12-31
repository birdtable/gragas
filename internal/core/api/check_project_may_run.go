package coreapi

// Whether a project check may run, and the plugins it then holds.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// mayRun says what check says of the engine's version, and the plugins the run
// takes, which the lock must hold as approved.
func mayRun(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book, got *pinnedRelease) (string, heldList, error) {
	engineRow, err := engineReady(engineMinimum(book), ask.Engine, asIs)
	if err != nil {
		return "", heldList{}, err
	}
	ships := checkedList(l, got)
	if err := lockApproved(ctx, p, ask.Plugins.Root, ships); err != nil {
		return "", heldList{}, err
	}
	return engineRow, ships, nil
}
