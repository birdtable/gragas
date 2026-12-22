package coreapi

import (
	"strconv"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// QuerySchema is the schema number of QueryDoc.
const QuerySchema = 1

// QueryHelp is the line to type after a query that is refused.
const QueryHelp = "gragas query --help"

// maskAnswer is a with each name of the list hidden in every text it holds, as
// a report's findings are: a row can quote a rule, a title or a path that
// holds one. No list leaves it as it is.
func maskAnswer(names *format.Names, a model.QueryAnswer) model.QueryAnswer {
	if names == nil {
		return a
	}
	a.Dir, a.Release = names.Mask(a.Dir), names.Mask(a.Release)
	for i, c := range a.Rows.Columns {
		a.Rows.Columns[i] = names.Mask(c)
	}
	for _, r := range a.Rows.Rows {
		for i, c := range r {
			r[i] = maskValue(names, c)
		}
	}
	all := func(texts []string) {
		for i, t := range texts {
			texts[i] = names.Mask(t)
		}
	}
	for i := range a.Undeclared {
		u := &a.Undeclared[i]
		u.Dimension, u.DeclaredIn = names.Mask(u.Dimension), names.Mask(u.DeclaredIn)
		all(u.Tags)
		all(u.Packages)
		all(u.Others)
	}
	a.Refused = names.Mask(a.Refused)
	return a
}

// QueryDoc is a query's answer as the document under --json. A row is a list
// in the columns' order, since two columns may have one name.
type QueryDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	// Word is the closing word: done, also for no rows, or refused, for a
	// package asked about that declares no tag the rulebook asks for.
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
	// Undeclared are the dimensions whose tags the query reads and packages of
	// the project declare none of.
	Undeclared []queryUndeclared `json:"undeclared"`
	// Error is why a query that is refused has no rows; an answer has none.
	Error *Error `json:"error,omitempty"`
}

// queryUndeclared is a dimension the rulebook asks for a tag of, and the
// packages that declare none.
type queryUndeclared struct {
	Dimension string `json:"dimension"`
	// WhenMissing is what the rulebook does then: refuse or warn.
	WhenMissing string   `json:"when_missing"`
	Tags        []string `json:"tags"`
	// Packages are the ones the query asks about, OtherPackages the rest.
	Packages      []string `json:"packages"`
	OtherPackages []string `json:"other_packages"`
	// DeclaredIn is the file that takes the tags, "" when no file does.
	DeclaredIn string `json:"declared_in"`
}

// QueryDocument is a as the document.
func QueryDocument(a model.QueryAnswer) QueryDoc {
	doc := QueryDoc{Schema: QuerySchema, Contract: model.ContractVersion, Command: "query", Word: string(model.Done), Dir: a.Dir, Release: a.Release,
		Columns: append([]string{}, a.Rows.Columns...), Rows: make([][]any, 0, len(a.Rows.Rows)), UndecidedRules: a.Undecided, Undeclared: []queryUndeclared{}}
	if a.Refused != "" {
		doc.Word, doc.Error = string(model.Refused), &Error{Kind: string(model.Refused), Msg: a.Refused, Hint: QueryHelp}
	}
	for _, r := range a.Rows.Rows {
		row := make([]any, len(r))
		for i, c := range r {
			row[i] = c
			if f, ok := c.(float64); ok {
				// JSON has no number for these
				switch s := strconv.FormatFloat(f, 'g', -1, 64); s {
				case "NaN", "+Inf", "-Inf":
					row[i] = s
				}
			}
		}
		doc.Rows = append(doc.Rows, row)
	}
	for _, u := range a.Undeclared {
		when := "refuse"
		if u.Warns {
			when = "warn"
		}
		doc.Undeclared = append(doc.Undeclared, queryUndeclared{Dimension: u.Dimension, WhenMissing: when, DeclaredIn: u.DeclaredIn,
			Tags: append([]string{}, u.Tags...), Packages: append([]string{}, u.Packages...), OtherPackages: append([]string{}, u.Others...)})
	}
	return doc
}
