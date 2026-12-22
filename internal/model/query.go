package model

// QueryFiles is the name a query reads the paths it was given by, as the list
// $files. No parameter takes it.
const QueryFiles = "files"

// QueryAsk is one query as it was typed: the SELECT, and the values bound to
// the names in it. No value is ever put into the SELECT's text.
type QueryAsk struct {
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
	// Undeclared are the dimensions that packages of the project declare no tag
	// of, where the rulebook asks for one and the query reads the tags. A query
	// that reads none has none.
	Undeclared []Undeclared
	// Undecided is how many rules in force could not be decided for the
	// packages asked about, over the dimensions that warn.
	Undecided int
	// Refused says why the query is refused for a package that declares no tag,
	// "" when it is answered. An answer that is refused has no rows.
	Refused string
}

// Undeclared is one dimension that packages of a project declare no tag of.
type Undeclared struct {
	Dimension string
	// Warns is a dimension that warns. The zero value refuses.
	Warns bool
	// Tags are the dimension's tags, as a pin declares them (kind:cli).
	Tags []string
	// Packages are those the query asks about that declare none, and Others the
	// rest of the project's that declare none, each by its folder.
	Packages, Others []string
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
