package coreapi

// The words an upgrade says as the names list lets them be said: each word of
// the project's or the release's is masked before it is escaped or joined, and
// the plan keeps the true ones, which its digest names.

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/project"
	mc "github.com/birdtable/gragas/internal/model/contract"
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

// closing is what the applied run says, and the line to type next.
func (u upgrading) closing(run string) (what, next string) {
	return "the project is at release " + u.in.Say(u.in.To) + " of " + u.in.Say(u.in.Rulebook) + alsoLeft(u.kept) + putBack(u.lost, run), "gragas check"
}

// codeOf is the checker code a release ships, by name, publisher and digest.
func codeOf(code []mc.CheckerCode) []project.CheckerCode {
	out := make([]project.CheckerCode, 0, len(code))
	for _, c := range code {
		out = append(out, project.CheckerCode{Name: string(c.Name), Publisher: string(c.Publisher), Digest: string(c.Digest)})
	}
	return out
}
