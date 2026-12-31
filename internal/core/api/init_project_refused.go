package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// refusedPlan is err, why init made no plan, as the run ends on it: a release
// refused, for its hash or for what it places, or a pin refused with its hint,
// ends the run refused and says the next step; again is the line to type
// after. A refusal whose word is not ready ends it so, and so does a release
// that asks for a newer gragas. Any other error, a disk or a network that
// failed, is itself and ends it failed.
func (f ProjectInit) refusedPlan(err error, again string, say func(string) string) error {
	if e, ok := errors.AsType[*entryFault](err); ok {
		f, err = e.of, e.err
	}
	if ref, ok := errors.AsType[*release.Refusal](err); ok {
		if ref.Word == model.NotReady {
			return &apply.NotReadyError{Reason: ref.Msg, Hint: ref.Hint, Advice: ref.Advice}
		}
		return &apply.RefusedError{Reason: ref.Msg, Hint: ref.Hint, Advice: ref.Advice}
	}
	if what, asks, ok := NewerEngine(err); ok {
		return &apply.NotReadyError{Reason: what, Hint: "install gragas " + asks + " or later", Advice: true}
	}
	ref, ok := errors.AsType[*release.Refused](err)
	switch {
	case !ok:
		return err
	case RefusedRelease(err):
		return &apply.RefusedError{Reason: err.Error(), Hint: wayOut(err, pinned{role: "project", rulebook: f.Rulebook, say: say}, f.refusedHint(ref, say)), Advice: true}
	}
	// the release is the one asked for, and what it places is refused
	why := "release " + f.Version + " of " + f.Rulebook + ": " + err.Error()
	if ref.Cause == release.FileChanged {
		// it changed in this machine's cache, which is no fault of the release
		return &apply.RefusedError{Reason: why, Hint: again}
	}
	return &apply.RefusedError{Reason: why, Advice: true,
		Hint: "ask the maintainer of " + f.Rulebook + " to mend release " + f.Version + ", or name another one with --version"}
}

// refusedHint is the next step over ref, a release refused though it was
// built. A content hash the form gives may be the wrong one, so the maintainer
// says the right one; where the tag states the hash, no flag mends what the
// tag holds. The hash of a move of the parts is the lock's, which nobody typed.
// The rulebook and the version are named as say lets them be said.
func (f ProjectInit) refusedHint(ref *release.Refused, say func(string) string) string {
	book := say(f.Rulebook)
	version := say(f.Version)
	if ref.Given && f.moved != nil {
		return holdHint(pinned{rulebook: book, version: version, field: lockFingerprint, say: say})
	}
	if ref.Given {
		return "ask the maintainer of " + book + " for the content hash of release " + version + ", and give that one with --content-hash"
	}
	return "ask the maintainer of " + book + " about release " + version + ", or name another one with --version"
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
