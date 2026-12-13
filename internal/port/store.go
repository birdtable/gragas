package port

import (
	"context"
	"errors"

	"github.com/birdtable/gragas/internal/model"
)

// ErrNotSelect is what Rulebook.Select's error matches when the text it is
// given is anything but one SELECT (or WITH ... SELECT) statement: a write, a
// second statement, a pragma or an attach. Nothing it names ran.
var ErrNotSelect = errors.New("the query is not one SELECT")

// ErrNoView is what Rulebook.View's error matches when the rulebook has no
// view of the name asked for.
var ErrNoView = errors.New("the rulebook has no such view")

// ErrClosed is what a method of a Rulebook answers after Close.
var ErrClosed = errors.New("the rulebook is closed")

// Store reads a rulebook folder into a store the core asks questions of: the
// rules, their scopes and tags, as tables, and the views built over them. It
// is the one port that speaks SQL, so no other package builds a query from
// data (D15). The files are the truth and what Load makes is a copy of them,
// kept as long as the Rulebook is open (D16, D19).
type Store interface {
	// Load reads the rulebook folder at root, its rules and its table files,
	// and answers the store made from them. A file that is not in the form the
	// rulebook writes is refused, naming the file and the line, and nothing
	// is answered; a folder with no rules is an empty rulebook, not an error.
	// A root that does not exist matches fs.ErrNotExist.
	Load(ctx context.Context, root model.Root) (Rulebook, error)
}

// Rulebook is one store, loaded and read only: nothing a caller sends changes
// a row or a file. It is safe for use by several goroutines at once. Close
// releases it, and every method after Close matches ErrClosed.
type Rulebook interface {
	// Select runs query, which must be one SELECT statement, with params bound
	// to its placeholders in order, and answers every row. A value of params is
	// a value and never part of the text. Anything but one SELECT matches
	// ErrNotSelect and runs nothing; a statement the store cannot run is an
	// error that says why, and answers no rows.
	Select(ctx context.Context, query string, params ...any) (model.StoreRows, error)
	// View answers every row of the view named name, in the order its
	// definition gives. A name that is no view matches ErrNoView.
	View(ctx context.Context, name string) (model.StoreRows, error)
	// Close releases the store. A second Close does nothing.
	Close() error
}
