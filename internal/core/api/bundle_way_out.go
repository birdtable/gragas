package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/release"
)

// wayOut is the way out of err, a release of rulebook refused: to ask for one
// made with gragas release where this one does not show that it is, and hint
// for any other cause.
func wayOut(err error, rulebook, hint string) string {
	if r, ok := errors.AsType[*release.Refused](err); ok && r.NotBuilt {
		return "ask the maintainer of " + rulebook + " for a release made with gragas release"
	}
	return hint
}
