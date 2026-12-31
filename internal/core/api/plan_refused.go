package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// OverARefusedRelease is whether out, a run that failed, ended over a release
// gragas refuses and left every file as it was: the plan could not be made, or
// what was written was put back. next is the way on its error names, "" for
// none, and advice whether that is words to act on and no line to type. A run
// that was not put back whole is a failure whatever its cause.
func OverARefusedRelease(out Outcome) (next string, advice, ok bool) {
	planned := out.Failure != nil && out.Failure.Kind() == apply.FailPlan
	if !planned && !out.RolledBack {
		return "", false, false
	}
	_, refused := errors.AsType[*release.Refused](out.Cause)
	if _, changed := errors.AsType[*project.CopyRefused](out.Cause); !refused && !changed {
		return "", false, false
	}
	next, advice = refusedNext(out.Cause)
	return next, advice, true
}

// wayOn is what a command's own stop says to do next: a line to type, or, with
// advice, words to act on.
type wayOn struct {
	hint   string
	advice bool
}

// toType is the way on that is line, to type as it stands.
func toType(line string) wayOn { return wayOn{hint: line} }

// advise is the way on that is text, words to act on.
func advise(text string) wayOn { return wayOn{hint: text, advice: true} }

// refusal is the refusal a command ends on before a plan, with word and msg and
// the way on w. The bool is true, for the caller that hands all three on.
func (w wayOn) refusal(word model.Word, msg string) (*model.Refusal, bool, error) {
	r, err := model.NewRefusal(word, msg, nil, w.hint)
	if err != nil {
		return &r, true, fmt.Errorf("make the refusal: %w", err)
	}
	if w.advice {
		r = r.AsAdvice()
	}
	return &r, true, nil
}

// refusedNext is the way on a command's own stop in err names, or the line of
// the release that could not be read, and whether it is advice, as the stop
// says.
func refusedNext(err error) (next string, advice bool) {
	if stop, ok := errors.AsType[*upgradeStop](err); ok {
		return stop.hint, stop.advice
	}
	if stop, ok := errors.AsType[*model.PresetStop](err); ok {
		return stop.Next, stop.Advice
	}
	if stop, ok := errors.AsType[*ledgerStop](err); ok {
		return stop.hint, stop.advice
	}
	return NextOf(err, ""), false
}

// lockedHint is the way on from err, the release the project l is held to
// refused: the lock to put back, or which release to take or to ask for
// (wayOut).
func lockedHint(err error, l project.Loaded) string {
	var held string
	at := l.Pin
	if lock := l.Records.Lock; lock.ReleaseVersion() != "" {
		held, at.Version = lock.First().Fingerprint, lock.First().Version
	}
	pin := sourceOf(at, held, lockFingerprint)
	return wayOut(err, pin, holdHint(pin))
}

// copyHint is the way on from err, a project not loaded since the cached copy
// of its release is not the one its lock names, and whether err is one: a line
// to type, the same for a command that ends refused on it and for one that ends
// not ready. fetch puts the lock's release in the place of a copy that changed,
// whether or not the pin was bumped past it, and refuses one whose source has
// another tree too, in words that name the way out.
func copyHint(err error) (hint string, ok bool) {
	if _, changed := errors.AsType[*project.CopyRefused](err); !changed {
		return "", false
	}
	return project.FetchLine, true
}

// ledgerStop is a ledger command over a release gragas refuses: it ends
// refused with msg, and wayOn says what to do.
type ledgerStop struct {
	msg string
	wayOn
	cause error
	// field says the request is what is wrong: it ends as usage.
	field bool
}

func (e *ledgerStop) Error() string { return e.msg }

// Unwrap is why the release was refused.
func (e *ledgerStop) Unwrap() error { return e.cause }
