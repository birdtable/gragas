package coreapi

import (
	"encoding/json"
	"strconv"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// QueryHelp is the line to type after a query that is refused.
const QueryHelp = "gragas query --help"

// maskAnswer is a with a login in an address hidden in its rows, and each name
// of the list hidden in every text it holds, as a report's findings are: a row
// can quote a rule, a title or a path that holds one. No list leaves all but
// the rows as it is.
func maskAnswer(names *format.Names, a model.QueryAnswer) model.QueryAnswer {
	say := rowSay(names)
	for _, r := range a.Rows.Rows {
		for i, c := range r {
			r[i] = maskValue(say, c)
		}
	}
	if names == nil {
		return a
	}
	a.Dir, a.Release = names.Mask(a.Dir), names.Mask(a.Release)
	for i, c := range a.Rows.Columns {
		a.Rows.Columns[i] = names.Mask(c)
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
	}
	a.Refused = names.Mask(a.Refused)
	all(a.Nested)
	for i, f := range a.Findings {
		a.Findings[i].Entity, a.Findings[i].File, a.Findings[i].Msg = names.Mask(f.Entity), names.Mask(f.File), names.Mask(f.Msg)
	}
	return a
}

// DocumentText is v as the document a run prints, "" where it cannot be.
func DocumentText(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return ""
	}
	return string(b) + "\n"
}

// QueryDocument is a as the document.
func QueryDocument(a model.QueryAnswer) model.QueryDoc {
	doc := model.QueryDoc{Unreleased: a.Unreleased, Schema: model.QuerySchema, Contract: model.ContractVersion, Command: "query", Word: string(model.Done), Dir: a.Dir, Release: a.Release,
		Columns: append([]string{}, a.Rows.Columns...), Rows: queryDocRows(a.Rows.Rows), UndecidedRules: a.Undecided, Undeclared: []model.QueryDocUndeclared{}, Findings: []model.QueryDocFinding{}}
	doc.NotChecked = append(doc.NotChecked, a.Nested...)
	if a.Unaged {
		doc.NotChecked = append(doc.NotChecked, NotCheckedQueryProofAge)
	}
	if a.TrialsUncounted != "" {
		doc.NotChecked = append(doc.NotChecked, a.TrialsUncounted)
	}
	if a.NoHistory {
		doc.NotChecked = append(doc.NotChecked, notCheckedNoHistory)
	}
	if a.SourceUnasked {
		doc.NotChecked = append(doc.NotChecked, sourceUnasked)
	}
	if a.Refused != "" {
		doc.Word, doc.Error = string(model.Refused), &model.Error{Kind: string(model.Refused), Msg: a.Refused, Hint: QueryHelp}
	}
	for _, u := range a.Undeclared {
		when := "refuse"
		if u.Warns {
			when = "warn"
		}
		doc.Undeclared = append(doc.Undeclared, model.QueryDocUndeclared{Dimension: u.Dimension, WhenMissing: when, DeclaredIn: u.DeclaredIn,
			Tags: append([]string{}, u.Tags...)})
	}
	for _, f := range a.Findings {
		doc.Findings = append(doc.Findings, model.QueryDocFinding{File: f.File, Line: f.Line, Message: f.Msg})
	}
	if a.Rules != nil {
		doc.Rules = json.RawMessage(a.Rules.Text)
	}
	if c := a.Cut; c != nil {
		doc.Cut = &model.QueryDocCut{From: c.From, Total: c.Total, LeftOut: c.Total - c.From - len(a.Rows.Rows), Tokens: c.Tokens, Limit: c.Limit}
	}
	return doc
}

// queryDocRows is rows as the document holds them: an empty list, never null,
// where there are none.
func queryDocRows(rows [][]any) [][]any {
	out := make([][]any, 0, len(rows))
	for _, r := range rows {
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
		out = append(out, row)
	}
	return out
}
