package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/release"
)

// wayOut is the way out of err, the release pin names refused: newerRelease for
// one with no rulebook.json, a release made with gragas release where this one
// does not show that it is, and hint for any other cause.
func wayOut(err error, pin pinned, hint string) string {
	r, ok := errors.AsType[*release.Refused](err)
	switch {
	case !ok || !r.NotBuilt:
		return hint
	case r.Cause == release.FileMissing:
		return newerRelease(pin)
	}
	return "ask the maintainer of " + pin.rulebook + " for a release made with gragas release"
}

// newerRelease is the way on from the release pin names, one this gragas does
// not read since it holds no rulebook.json. It names no command, as the one that
// moves a project is for the release notes to say; a rulebook that pins its
// parent or an import is no project, and is not told of them.
func newerRelease(pin pinned) string {
	if pin.role == "parent" || pin.role == "import" || pin.role == "base" {
		return "pin a newer release of " + pin.rulebook + ", or ask its maintainer for one"
	}
	return "take a newer release of " + pin.rulebook + ", or ask its maintainer for one (the release notes of gragas say how a project on an older one is moved)"
}
