package coreapi

import (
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
	MissingTags []queryMissingTag `json:"missing_tags"`
}

// queryMissingTag is a package that declares no tag of a dimension that asks
// for one.
type queryMissingTag struct {
	Package   string `json:"package"`
	Dimension string `json:"dimension"`
}

// QueryDocument is a as the document.
func QueryDocument(a model.QueryAnswer) QueryDoc {
	doc := QueryDoc{Schema: QuerySchema, Contract: model.ContractVersion, Command: "query", Word: string(model.Done), Dir: a.Dir, Release: a.Release,
		Columns: append([]string{}, a.Rows.Columns...), Rows: make([][]any, 0, len(a.Rows.Rows)), MissingTags: []queryMissingTag{}}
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
		doc.MissingTags = append(doc.MissingTags, queryMissingTag{Package: m.Package, Dimension: m.Dimension})
	}
	return doc
}
