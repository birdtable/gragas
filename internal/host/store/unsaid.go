package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/go-sql/load"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/birdtable/gragas/internal/port"
)

// unsaidError is a failed load in words of this package's own: the failure's
// may repeat what a line holds, and so may those of a wrapper or a cause of
// it. errors.Is and errors.As reach the failure.
type unsaidError struct {
	where string
	why   string
	err   error
	// unplaced is whether where names a table alone, with no file and no line.
	unplaced bool
}

// Error names the lines, and says why in the words of a known kind, or that
// the reason is left out.
func (u *unsaidError) Error() string {
	if u.why == "" {
		return u.where + " was not loaded, and the reason is left out, since it may repeat an address that is not shown"
	}
	return u.where + " was not loaded, since " + u.why + ", and what it holds is not shown"
}

// Is is whether u matches port.ErrRowUnplaced, which its words do not repeat.
func (u *unsaidError) Is(target error) bool { return u.unplaced && target == port.ErrRowUnplaced }

// Unwrap is the failure as it came.
func (u *unsaidError) Unwrap() error { return u.err }

// sayable is err, a failed load, as it may be said: by its lines' numbers and
// its kind, never by its own words.
func sayable(err error) error {
	where := "it"
	if chunk, ok := errors.AsType[*load.ChunkError](err); ok {
		where = fmt.Sprintf("one of lines %d to %d", chunk.First, chunk.Last)
	} else if line, ok := errors.AsType[*jsonl.LineError](err); ok {
		where = fmt.Sprintf("line %d", line.Line)
	}
	return &unsaidError{where: where, why: whyNotLoaded(err), err: err}
}

// whyNotLoaded is what the kind of err says of a failed load, and "" for a
// kind that is not known here.
func whyNotLoaded(err error) string {
	const misfit = "a value does not fit its column"
	if de, ok := errors.AsType[*duckdb.Error](err); ok {
		switch de.Type {
		case duckdb.ErrorTypeConstraint:
			return "a key or another constraint of the table refuses it"
		case duckdb.ErrorTypeConversion, duckdb.ErrorTypeOutOfRange:
			return misfit
		case duckdb.ErrorTypeIO:
			return "the database could not read or write its files"
		case duckdb.ErrorTypeOutOfMemory:
			return "the database ran out of memory"
		default:
			return ""
		}
	}
	for _, known := range []struct {
		kind error
		why  string
	}{
		{load.ErrUnknownColumn, "a member names no column of the table"},
		{load.ErrMissingColumn, "a column that needs a value has none"},
		{load.ErrColumnType, misfit},
		{jsonl.ErrDuplicateName, "a member is named twice"},
		{jsonl.ErrBlankLine, "the line is blank"},
		{jsonl.ErrNotObject, "the line is not a JSON object"},
		{jsonl.ErrNotCanonical, "the line is not in canonical form"},
		{jsonl.ErrLineTooLong, "the line is too long"},
		{jsonl.ErrInexactInteger, "an integer is not written with its exact digits"},
		{context.Canceled, "the run was stopped"},
		{context.DeadlineExceeded, "the time for it ran out"},
	} {
		if errors.Is(err, known.kind) {
			return known.why
		}
	}
	return ""
}
