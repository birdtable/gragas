package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/apply"
)

// unopened is the refusal of a file whose plugins did not open, for err: not
// ready on the way to them, and err where there is none.
func (o ownSettings) unopened(err error) error {
	next, ok := PluginNext(err)
	if !ok {
		return &maskedError{err: err, text: saidSentence(err.Error(), o.say)}
	}
	way := o.wayTo(err, next)
	return &apply.NotReadyError{Reason: saidSentence(err.Error(), o.say), Hint: way.hint, Advice: way.advice}
}

// wayTo is the way on where a plugin did not open or build, with err or none:
// other, a line on the project's own plugins, or, for a release the project does
// not hold yet, its approval or a word to who made it, since none of its plugins
// is installed by hand.
func (o ownSettings) wayTo(err error, other string) wayOn {
	if o.release == nil {
		if PluginProse(err) {
			return advise("to mend the lock, " + rowsAnew)
		}
		return toType(other)
	}
	if _, ok := errors.AsType[*UnapprovedPlugin](err); ok {
		return o.release.way()
	}
	return advise("ask the maintainers of the rulebook to mend the plugins of the release")
}
