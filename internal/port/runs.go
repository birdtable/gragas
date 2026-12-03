package port

// Undo is how a run that wrote is put back, for a person to read in its
// record: the lines to type, and why they work.
type Undo struct {
	Lines []string
	Why   string
}

// Runs keeps the record of every run that writes.
type Runs interface {
	// Begin opens the record of a run in the log at path: the command line
	// as typed, and the build that runs it. A record that cannot be written
	// says so at Err, never by stopping the run.
	Begin(path string, argv []string, build string) Run
}

// Run is one run's record, open until Finish.
type Run interface {
	// ID is the run's id, for a person to quote.
	ID() string
	// Change records one change the run really made.
	Change(line string)
	// WayBack records how the run is put back.
	WayBack(u Undo)
	// Finish closes the record with the exit code and the word the run
	// ended on, and what it said.
	Finish(code int, word, what string)
	// Err is the first error writing the record met, nil when none.
	Err() error
}

// TOML reads a TOML document into maps and lists of the plain kinds
// (map[string]any, []any, string, bool, int64, float64): the one reader of
// the config checker, for the secrets scanner's config file.
type TOML interface {
	Read(data []byte) (map[string]any, error)
}
