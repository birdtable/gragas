package coreapi

import (
	"encoding/json"
	"strconv"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// QuerySchema is the schema number of QueryDoc.
const QuerySchema = 1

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
	for i, m := range a.Missing {
		a.Missing[i] = model.MissingTag{Package: names.Mask(m.Package), Dimension: names.Mask(m.Dimension)}
	}
	for i, f := range a.Findings {
		a.Findings[i].Entity, a.Findings[i].File, a.Findings[i].Msg = names.Mask(f.Entity), names.Mask(f.File), names.Mask(f.Msg)
	}
	return a
}

// QueryDoc is a query's answer as the document under --json. A row is a list
// in the columns' order, since two columns may have one name.
type QueryDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	// Word is the closing word: always done, also for no rows.
	Word string `json:"word"`
	// Dir is the folder of the rulebook below its root, "" for the root.
	Dir string `json:"dir"`
	// Release is the pinned release that was read, "" for a folder.
	Release string   `json:"release"`
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
	// MissingTags are the packages whose rules are not known in full.
	MissingTags []QueryMissingTag `json:"missing_tags"`
	// Findings are those of the project's settings file.
	Findings []queryFinding `json:"findings"`
	// Cut is there where the size guard left rows out.
	Cut *queryCut `json:"cut,omitempty"`
	// Rules is the grouped answer to a question of files.
	Rules json.RawMessage `json:"rules,omitempty"`
}

// queryFinding is one finding of the project's settings file.
type queryFinding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// queryCut is the part of an answer that Rows holds.
type queryCut struct {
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

// QueryMissingTag is a package that declares no tag of a dimension that asks
// for one.
type QueryMissingTag struct {
	Package   string `json:"package"`
	Dimension string `json:"dimension"`
}

// QueryDocument is a as the document.
func QueryDocument(a model.QueryAnswer) QueryDoc {
	doc := QueryDoc{Schema: QuerySchema, Contract: model.ContractVersion, Command: "query", Word: string(model.Done), Dir: a.Dir, Release: a.Release,
		Columns: append([]string{}, a.Rows.Columns...), Rows: make([][]any, 0, len(a.Rows.Rows)), MissingTags: []QueryMissingTag{}, Findings: []queryFinding{}}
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
	for _, m := range a.Missing {
		doc.MissingTags = append(doc.MissingTags, QueryMissingTag{Package: m.Package, Dimension: m.Dimension})
	}
	for _, f := range a.Findings {
		doc.Findings = append(doc.Findings, queryFinding{File: f.File, Line: f.Line, Message: f.Msg})
	}
	if a.Rules != nil {
		doc.Rules = a.Rules.Text
	}
	if c := a.Cut; c != nil {
		doc.Cut = &queryCut{From: c.From, Total: c.Total, LeftOut: c.Total - c.From - len(a.Rows.Rows), Tokens: c.Tokens, Limit: c.Limit}
	}
	return doc
}
