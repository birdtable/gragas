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

// ErrClosed is what a method of a Rulebook answers after Close.
var ErrClosed = errors.New("the store is closed")

// Store makes a store the core asks questions of from table definitions and
// the bytes of files, both handed over by the caller: the port reads no folder,
// takes no path and holds no table, view or rule of the product (D15, D30). The
// files are the truth and what Load makes is a copy of them, kept as long as
// the Rulebook is open (D16, D19).
type Store interface {
	// Load makes the store from definitions, the tables as the contract context
	// renders them to JSON, and files, the bytes of the files the Tree adapter
	// listed and judged. Definitions that are empty or are not the
	// rendering of tables are refused, and so is a file that is not in the form
	// the definitions name, naming the file and the line; nothing is answered
	// then. No files is an empty rulebook, not an error.
	Load(ctx context.Context, definitions []byte, files []model.StoreFile) (Rulebook, error)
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
	// Close releases the store. A second Close does nothing.
	Close() error
}
