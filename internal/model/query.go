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
