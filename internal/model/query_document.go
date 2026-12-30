package model

// QuerySchema is the schema number of QueryDoc.
const QuerySchema = 1

// QueryDoc is a query's answer as the document under --json. A row is a list
// in the columns' order, since two columns may have one name.
type QueryDoc struct {
	// Unreleased is the folder --try-rulebook read in the pinned release's place:
	// an answer that holds it is not of a release, and no gate may take it for
	// one. nil without the flag.
	Unreleased *UnreleasedRulebook `json:"unreleased_rulebook,omitempty"`
	Schema     int                 `json:"schema"`
	Contract   string              `json:"contract"`
	Command    string              `json:"command"`
	// Word is the closing word: done, also for no rows, or refused, for a tag
	// the rulebook asks for and the project does not declare.
	Word string `json:"word"`
	// Dir is the folder of the rulebook below its root, "" for the root.
	Dir string `json:"dir"`
	// Release is the pinned release that was read, "" for a folder.
	Release string   `json:"release"`
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	// UndecidedRules is how many rules in force could not be decided for the
	// packages asked about.
	UndecidedRules int `json:"undecided_rules"`
	// Undeclared are the dimensions the project declares no tag of, where the
	// query reads the tags.
	Undeclared []QueryDocUndeclared `json:"undeclared"`
	// NotChecked is what the answer was read without checking.
	NotChecked []string `json:"not_checked,omitempty"`
	// Error is why a query that is refused has no rows; an answer has none.
	Error *Error `json:"error,omitempty"`
	// Findings are those of the project's settings file.
	Findings []QueryDocFinding `json:"findings"`
	// Cut is there where the size guard left rows out. A refused answer has none.
	Cut *QueryDocCut `json:"cut,omitempty"`
	// Rules is the grouped answer to a question of files, its JSON as it is.
	Rules any `json:"rules,omitempty"`
}

// QueryDocFinding is one finding of the project's settings file.
type QueryDocFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// QueryDocCut is the part of an answer that Rows holds.
type QueryDocCut struct {
	// From is the rows given before these, Total the rows of the whole answer
	// and LeftOut those still to give.
	From    int `json:"from"`
	Total   int `json:"total_rows"`
	LeftOut int `json:"left_out"`
	// Tokens is the estimate of the whole answer and Limit the size guard.
	Tokens int `json:"tokens"`
	Limit  int `json:"limit"`
	// Next is the command that gives the rows from here on, "" after the last.
	Next string `json:"next"`
}

// QueryDocUndeclared is a dimension the rulebook asks for a tag of, and the
// project declares none.
type QueryDocUndeclared struct {
	Dimension string `json:"dimension"`
	// WhenMissing is what the rulebook does then: refuse or warn.
	WhenMissing string   `json:"when_missing"`
	Tags        []string `json:"tags"`
	// DeclaredIn is the file that takes the tags, "" when no file does.
	DeclaredIn string `json:"declared_in"`
}

// Error is why a run did not get there: its kind, from the exit code, the
// message and the line to type.
type Error struct {
	Kind string `json:"kind"`
	Msg  string `json:"msg"`
	Hint string `json:"hint,omitempty"`
}

// QueryRefused is a query that is not answered: a path no file of the project
// can have, or a statement the store does not run. It ends refused.
type QueryRefused struct {
	Msg string
	Err error
}

func (e *QueryRefused) Error() string { return e.Msg }
func (e *QueryRefused) Unwrap() error { return e.Err }

// QueryUsage is a query that was not typed as one can be: it ends usage.
type QueryUsage struct{ Msg string }

func (e *QueryUsage) Error() string { return e.Msg }
