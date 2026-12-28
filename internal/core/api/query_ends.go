package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// storeNotReady is a load's error: a rulebook the store refuses is one to mend
// first, and any other is the engine's own.
func storeNotReady(err error) error {
	if errors.Is(err, port.ErrRulebookRefused) {
		return &queryNotReady{msg: "the store refuses the rulebook: " + err.Error(), err: err}
	}
	return err
}

// queryNotReady is why a query found no rules ready to read. It matches
// ErrNotReady, whose words the closing word already says.
type queryNotReady struct {
	msg string
	err error // nil when nothing beneath failed
}

func (e *queryNotReady) Error() string        { return e.msg }
func (e *queryNotReady) Is(target error) bool { return target == ErrNotReady }
func (e *queryNotReady) Unwrap() error        { return e.err }

// QueryInforms says whether err, of Query or QueryProject, says only that the
// question has no answer yet: no project or rulebook, a release not fetched, a
// rulebook not all there as tables, or a manifest that names what its pin does
// not. A hook says such an end as a person is told it. All else is a mistake in the line or a
// fault, a pin or a store that is broken and a pin whose source is no folder
// among them, and so is an error not known here.
func QueryInforms(err error) bool {
	if errors.Is(err, errNotClosed) || errors.Is(err, port.ErrUnavailable) {
		return false
	}
	if nr, ok := errors.AsType[*queryNotReady](err); ok {
		return nr.err == nil
	}
	if _, ok := errors.AsType[*project.NoSource](err); ok {
		return false
	}
	if _, ok := errors.AsType[*project.NotReady](err); ok {
		return true
	}
	if _, ok := errors.AsType[*project.Widened](err); ok {
		return true
	}
	if _, ok := errors.AsType[*project.InNested](err); ok {
		return true
	}
	return errors.Is(err, port.ErrNotFetched) || errors.Is(err, ErrNoBook)
}

// QueryNext is the line to type after a query that found no rules ready to
// read; pinned says a project's were asked, and line is the caller's line
// maker, as ProjectNext takes it.
func QueryNext(err error, pinned bool, line func([]string) (string, error)) string {
	if !pinned && errors.Is(err, port.ErrRulebookRefused) {
		return "gragas validate"
	}
	if IsUnrunPlugin(err) {
		return NextOf(err, "")
	}
	if next := ProjectNext(err, "gragas query", line); next != "" {
		return next
	}
	// The refusal names the manifest, with a listed name in its path hidden.
	if _, ok := errors.AsType[*project.Widened](err); ok {
		return "edit the manifest, then run gragas query"
	}
	return "gragas version"
}
