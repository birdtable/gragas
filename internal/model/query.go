package model

// QueryFiles is the name a query reads the paths it was given by, as the list
// $files. No parameter takes it.
const QueryFiles = "files"

// QueryAsk is one query as it was typed: the SELECT, and the values bound to
// the names in it. No value is ever put into the SELECT's text.
type QueryAsk struct {
	// SQL is the SELECT, or the name of a saved query, as it was typed.
	SQL string
	// Files are the paths asked about, as they were typed, bound as one list
	// to $files. nil is none given, which is not the same as an empty list.
	Files []string
	// Params are bound as text, each to $ and its name.
	Params []QueryParam
	// Flags are the settings this call gives over every other source, by
	// their names. nil is none.
	Flags map[string]int
	// Offset is how many rows of the answer an earlier call already gave.
	Offset int
	// Rules asks for the rules for Files in place of a SELECT, and SQL is not
	// read. All, JSON and Next are read with it alone.
	Rules bool
	// All adds the proposed rules to those in force.
	All bool
	// JSON asks for the rules as their document, and text where false.
	JSON bool
	// Next is the command that gives the rows from offset on.
	Next func(offset int) string
}

// QueryParam is one value of a query and the name it is bound to.
type QueryParam struct{ Name, Value string }

// QueryAnswer is what the store answered.
type QueryAnswer struct {
	// Dir is the rulebook's folder below the root of its repository, "" for
	// the root itself.
	Dir string
	// Release is the pinned release that was read, "" for a rulebook's folder.
	Release string
	Rows    StoreRows
	// Missing are the packages of the project that declare no tag of a
	// dimension that refuses that: which rules apply to them is not known in
	// full, so an answer about them is said with it.
	Missing []MissingTag
	// Findings are what the project's settings file holds that no setting
	// reads; every caller prints them.
	Findings []Finding
	// Cut says which rows Rows holds where the size guard left any out, nil
	// for a whole answer.
	Cut *QueryCut
	// Rules is the answer to a question of files, nil for a SELECT's.
	Rules *QueryRules
}

// QueryRules is the rules for some files, rendered and held to the size
// guard.
type QueryRules struct {
	// Text is the grouped answer, as text or as its document.
	Text []byte
	// Rows are the rules under each scope that held, counted in every group,
	// and Groups those scopes, both before the guard.
	Rows, Groups int
}

// QueryCut is the part of an answer that the size guard let through.
type QueryCut struct {
	// From is the rows before these, Total the rows of the whole answer.
	From, Total int
	// Tokens is the estimate of the whole answer and Limit the guard.
	Tokens, Limit int
	// NextHidden says the command that gives the next rows would hold a
	// listed name, so no command is to be written.
	NextHidden bool
}

// QueryStopped is Rulebook.Select's error for a statement that was run and did
// not answer: one the engine refuses, such as a table that is not there, or one
// past a limit. Why says so to a person, on one line.
type QueryStopped struct {
	Why string
	Err error
}

func (e *QueryStopped) Error() string { return e.Why }
func (e *QueryStopped) Unwrap() error { return e.Err }
