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
	// Printed is all a hook prints for an answer. Where it is given, the size
	// guard counts it, and not the answer's rows alone.
	Printed func(QueryAnswer) string
}

// QueryParam is one value of a query and the name it is bound to.
type QueryParam struct{ Name, Value string }

// QueryUnheld is what a rulebook's files cannot answer, said to a query that
// reads it.
type QueryUnheld struct {
	// Trials is why the releases of the rules on trial were not counted.
	Trials string
	// History says there is no history to read.
	History bool
}

// QueryAnswer is what the store answered.
type QueryAnswer struct {
	// Unreleased is as QueryDoc's.
	Unreleased *UnreleasedRulebook
	// Dir is the rulebook's folder below the root of its repository, "" for
	// the root itself.
	Dir string
	// Release is the pinned release that was read, "" for a rulebook's folder.
	Release string
	// LockedRead is the release the pin names, whose copy was read for the
	// project's facts and held to the lock, "" for a pin that names a folder.
	// Release is not it: a --try-rulebook run is judged by no release. It is
	// not in the document.
	LockedRead string
	Rows       StoreRows
	// Undeclared are the dimensions that the project declares no tag of, where
	// the rulebook asks for one and the query reads the tags. A query that reads
	// none has none.
	Undeclared []Undeclared
	// Unaged is a standing read from a grid whose results are read as written:
	// their age is not compared.
	Unaged bool
	// TrialsUncounted says why the releases of the rules on trial, which the
	// query reads, were not counted; "" where there is nothing to say.
	TrialsUncounted string
	// NoHistory says the query reads the history and the pinned release holds
	// none.
	NoHistory bool
	// SourceUnasked says the pinned release was read from the installed package,
	// and its source was not asked whether it has it.
	SourceUnasked bool
	// Undecided is how many rules in force could not be decided for the
	// packages asked about, for want of a kind.
	Undecided int
	// Nested name the files asked about that a nested project's pin answers
	// for, one line each with what to run there. They are in no row.
	Nested []string
	// Refused says why the query is refused for a tag that is not declared,
	// "" when it is answered. An answer that is refused has no rows.
	Refused string
	// Findings are what the project's settings file holds that no setting
	// reads; every caller prints them.
	Findings []Finding
	// Cut says which rows Rows holds where the size guard left any out, nil
	// for a whole answer.
	Cut *QueryCut
	// Guard is the size guard of the call in tokens, set where the rows are
	// still to be held to what is printed.
	Guard int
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
	// Cut says Text leaves rows out.
	Cut bool
}

// QueryCut is the part of an answer that the size guard let through.
type QueryCut struct {
	// From is the rows before these, Total the rows of the whole answer.
	From, Total int
	// Tokens is the estimate of the whole answer and Limit the guard.
	Tokens, Limit int
	// NextHidden says the command that gives the next rows would hold a
	// listed name or a login, so no command is to be written.
	NextHidden bool
}

// Undeclared is one dimension that a project declares no tag of.
type Undeclared struct {
	Dimension string
	// Warns is a dimension that warns. The zero value refuses.
	Warns bool
	// Tags are the dimension's tags, as a pin declares them (kind:cli).
	Tags []string
	// DeclaredIn is the pin that takes the tags, "" when a pin takes no tag of
	// the dimension.
	DeclaredIn string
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
