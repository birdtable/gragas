package port

import (
	"context"
	"errors"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/model"
)

// ErrNotSelect is what Rulebook.Select's error matches when the text it is
// given is anything but one SELECT (or WITH ... SELECT) statement: a write, a
// second statement, a pragma or an attach. Nothing it names ran.
var ErrNotSelect = errors.New("the query is not one SELECT")

// ErrReachesFile is what Rulebook.Select's error matches, with ErrNotSelect,
// when the engine refuses a query that reaches for a file or an address. A
// query that needs more memory than it may take reaches for one too, to spill,
// and the engine says the same of both.
var ErrReachesFile = errors.New("the query reaches for a file, to read it or to spill past its memory")

// ErrRulebookRefused is what Store.Load's error matches when it refuses the rulebook
// itself: no tables, a file not in the form a table names, a row that breaks a
// key, a check that returns a row. An error that does not match it is the
// engine's own failure (a cancelled context, a store that could not start),
// and says nothing of the rulebook.
var ErrRulebookRefused = errors.New("the store refuses what it was handed")

// ErrNotReady is what an error matches when this machine is not set up for what
// was asked, and its words say what to set. It is said of no rulebook.
var ErrNotReady = errors.New("not ready")

// ErrRowUnplaced is what a refusal that matches ErrRulebookRefused matches too
// when a constraint refused a row as one table was filled from others: it names
// the table, and no file and no line.
var ErrRowUnplaced = errors.New("the store names no file and no line for the row it refuses")

// ErrClosed is what a method of a Rulebook answers after Close.
var ErrClosed = errors.New("the store is closed")

// A TableCheck is a rule of the tables that a CHECK cannot hold, because it
// reads a row of another table. It has the shape of ddl.Reference: a name, a
// comment and a SELECT that returns the offending rows, none when the rule
// holds, so adopting go-sql's own check later is a change of type.
type TableCheck struct {
	Name    string // what the rule is, as a short phrase
	Comment string // why the rule holds
	Query   string // the rows that break it, each the id of the one that does
}

// A Definition is a named SELECT the core keeps over the tables, so a question
// it asks often is written once and read by its name. Name is what the core
// calls it by and Query the one SELECT that makes its rows; the store makes it
// after the tables and refuses a Query that is not one SELECT or reads what
// is not there.
type Definition struct {
	Name  string // what the core calls it by
	Query string // the one SELECT that makes its rows
}

// A Named is a param of Select bound to the placeholder of its name, $name in
// the query, where a plain param is bound to a placeholder by its place. Value
// is a value a plain param may be, or a []string, which is bound as one list. A
// query is given named params alone or plain ones alone.
type Named struct {
	Name  string // the placeholder's name, without its $
	Value any
}

// Store makes a store the core asks questions of from table values and the
// bytes of files, both handed over by the caller: the port reads no folder,
// takes no path and holds no table, view or rule of the product. The
// files are the truth and what Load makes is a copy of them, kept as long as
// the Rulebook is open.
type Store interface {
	// Load makes the store from tables, the ddl values the contract context
	// declares, checks, the rules over them that a table cannot hold,
	// definitions, the named SELECTs kept over them, and files, the bytes of the files the Tree adapter listed and judged. No tables is
	// refused, and so is a file that is not in the form the tables name,
	// naming the file and the line; nothing is answered then. A check that
	// returns a row refuses the load: every check runs, and the refusal carries all
	// that found one as model.BrokenChecks. Every such refusal matches ErrRulebookRefused. No files is an empty rulebook, not an
	// error.
	Load(ctx context.Context, tables []ddl.Table, checks []TableCheck, definitions []Definition, files []model.StoreFile) (Rulebook, error)
}

// Rulebook is one store, loaded and read only: nothing a caller sends changes
// a row or a file. It is safe for use by several goroutines at once. Close
// releases it, and every method after Close matches ErrClosed.
type Rulebook interface {
	// Select runs query, which must be one SELECT statement, with params bound
	// to its placeholders in order, or by name for a Named, and answers every
	// row. A value of params is a value and never part of the text. Anything but one SELECT matches
	// ErrNotSelect and runs nothing; a statement the store cannot run is a
	// *model.QueryStopped, and answers no rows.
	Select(ctx context.Context, query string, params ...any) (model.StoreRows, error)
	// Close releases the store. A second Close does nothing.
	Close() error
}
