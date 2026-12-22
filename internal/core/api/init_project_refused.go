package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/release"
)

// refusedPlan is err, why init's plan read no release, as the run ends on it:
// a release refused, or a pin refused with its hint, ends the run refused and
// says the next step; any other error, a disk or a network that failed, is
// itself and ends it failed.
func (f ProjectInit) refusedPlan(err error) error {
	if ref, ok := errors.AsType[*release.Refusal](err); ok {
		return &apply.RefusedError{Reason: ref.Msg, Hint: ref.Hint}
	}
	if !RefusedRelease(err) {
		return err
	}
	return &apply.RefusedError{Reason: err.Error(), Hint: wayOut(err, f.Rulebook, f.refusedHint(err))}
}

// refusedHint is the next step over a release refused though it was built. A
// content hash the form gives may be the wrong one, so the maintainer says the
// right one; where the tag states the hash, no flag mends what the tag holds.
func (f ProjectInit) refusedHint(err error) string {
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.Given {
		return "ask the maintainer of " + f.Rulebook + " for the content hash of release " + f.Version + ", and give that one with --content-hash"
	}
	return "ask the maintainer of " + f.Rulebook + " about release " + f.Version + ", or name another one with --version"
}
