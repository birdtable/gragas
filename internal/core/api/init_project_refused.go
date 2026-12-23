package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/release"
)

// refusedPlan is err, why init made no plan, as the run ends on it: a release
// refused, for its hash or for what it places, or a pin refused with its hint,
// ends the run refused and says the next step; again is the line to type
// after. Any other error, a disk or a network that failed, is itself and ends
// it failed.
func (f ProjectInit) refusedPlan(err error, again string) error {
	if ref, ok := errors.AsType[*release.Refusal](err); ok {
		return &apply.RefusedError{Reason: ref.Msg, Hint: ref.Hint}
	}
	ref, ok := errors.AsType[*release.Refused](err)
	switch {
	case !ok:
		return err
	case RefusedRelease(err):
		return &apply.RefusedError{Reason: err.Error(), Hint: wayOut(err, f.Rulebook, f.refusedHint(ref))}
	}
	// the release is the one asked for, and what it places is refused
	hint := "ask the maintainer of " + f.Rulebook + " to mend release " + f.Version + ", or name another one with --version"
	if ref.Cause == release.FileChanged {
		// it changed in this machine's cache, which is no fault of the release
		hint = again
	}
	return &apply.RefusedError{Reason: "release " + f.Version + " of " + f.Rulebook + ": " + err.Error(), Hint: hint}
}

// refusedHint is the next step over ref, a release refused though it was
// built. A content hash the form gives may be the wrong one, so the maintainer
// says the right one; where the tag states the hash, no flag mends what the
// tag holds.
func (f ProjectInit) refusedHint(ref *release.Refused) string {
	if ref.Given {
		return "ask the maintainer of " + f.Rulebook + " for the content hash of release " + f.Version + ", and give that one with --content-hash"
	}
	return "ask the maintainer of " + f.Rulebook + " about release " + f.Version + ", or name another one with --version"
}

// typedAgain is line, init's own, as a sentence of a refusal says to type it
// after: whole, or init's help where say would hide a word of it, since a
// person would type the mask.
func typedAgain(line string, say func(string) string) string {
	if losesWord(line, say) {
		return "gragas init --help"
	}
	return line
}
