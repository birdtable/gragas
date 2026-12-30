package coreapi

// The words an upgrade says as the names list lets them be said: each word of
// the project's or the release's is masked before it is escaped or joined, and
// the plan keeps the true ones, which its digest names.

import (
	"errors"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// upToDate is ErrNothingToUpgrade with its words.
type upToDate struct{ said project.Said }

func (e *upToDate) Error() string { return e.said(asIs) }
func (e *upToDate) Unwrap() error { return ErrNothingToUpgrade }

// upToDateBy is err with the words of an upToDate as say has them, and any other
// error as it is.
func upToDateBy(err error, say func(string) string) error {
	done, ok := errors.AsType[*upToDate](err)
	if !ok {
		return err
	}
	return &upToDate{said: func(func(string) string) string { return done.said(say) }}
}

// howChosen is how an upgrade's target was chosen, in the plan's words: those
// before and after the file or the folder at, "" for none.
type howChosen struct{ before, at, after string }

func (h howChosen) String() string { return h.said(asIs) }

func (h howChosen) said(say func(string) string) string {
	return h.before + saidBy("/", h.at, say) + h.after
}

// upgradePlanError is err as the plan under the lock ends on it: a project
// that is not ready says so, and any other error is itself.
func upgradePlanError(err error) error {
	if stop, ok := errors.AsType[*upgradeStop](err); ok && stop.word == model.NotReady {
		return &apply.NotReadyError{Reason: stop.msg, Hint: stop.hint, Advice: stop.advice}
	}
	return err
}

// codeOf is the checker code a release ships.
func codeOf(code []model.ListedChecker) []project.CheckerCode {
	out := make([]project.CheckerCode, 0, len(code))
	for _, c := range code {
		out = append(out, project.CheckerCode{Name: string(c.Name), Publisher: string(c.Publisher), Digest: string(c.Digest), From: c.From})
	}
	return out
}
