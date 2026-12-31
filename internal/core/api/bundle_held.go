package coreapi

// Why a pinned release was not read, held back where the project may not be
// told it.

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// holdBack is err, why the release listed as table was not read, said as the
// project of pin may be told it.
func (pin pinned) holdBack(err error, table []byte) error {
	if err != nil && heldFrom(pin, table) {
		return heldCause(err)
	}
	return err
}

// heldFrom is whether why a release could not be read is a text the
// project may not be told: a project's pin that is not marked, and a release
// that may be private by table, its rulebook.json. A rulebook reads its base and a mapped rulebook in its
// own repository, which is told.
func heldFrom(pin pinned, table []byte) bool {
	return !pin.marked && pin.role != "base" && pin.role != "mapped rulebook" && !tableSaysPublic(table)
}

// heldCause is err, why a release's tables were not read, with its words held
// back and its kind kept. A run that was stopped says so.
func heldCause(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if r, ok := errors.AsType[*release.Refused](err); ok {
		return &release.Refused{Cause: r.Cause, NotBuilt: r.NotBuilt, Given: r.Given, Msg: model.HeldText}
	}
	// it holds the document's kind and two contract versions, and no more
	if newer, ok := errors.AsType[*contract.NotReady](err); ok {
		return newer
	}
	for _, kind := range []error{port.ErrRulebookRefused, format.ErrBadTables} {
		if errors.Is(err, kind) {
			return fmt.Errorf("%w: %s", kind, model.HeldText)
		}
	}
	return errors.New("the release's tables were not read, and why is " + model.HeldText)
}
