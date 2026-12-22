// Package asking is the asking context: the saved queries, gragas's own and a
// rulebook's, and the answer to "the rules for these files".
package asking

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ShippedFile is the path, among the program's assets, of the queries gragas
// ships.
const ShippedFile = "queries/saved_queries.jsonl"

// DocumentsFile is the path of the shipped queries that read a document in
// steps.
const DocumentsFile = "queries/document_queries.jsonl"

// RulesForFiles is the name of the shipped query that answers which rules apply
// to some files.
const RulesForFiles = "rules-for-files"

// ErrNoQuery is the refusal of a name no saved query has.
var ErrNoQuery = errors.New("asking: no saved query has this name")

// A Query is one row of saved_queries.
type Query struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	SQL         string `json:"sql"`
}

// Set is the queries that can be run: the shipped rows with the rulebook's own
// rows added, in name order. Each argument is a saved_queries file, and a
// rulebook without one passes nil. A rulebook's row with a shipped name is a
// finding, and the shipped query stands.
func Set(shipped, own []byte) ([]Query, []model.Finding, error) {
	out, err := read(shipped)
	if err != nil {
		return nil, nil, fmt.Errorf("asking: the shipped queries: %w", err)
	}
	added, err := read(own)
	if err != nil {
		return nil, nil, fmt.Errorf("asking: the rulebook's queries: %w", err)
	}
	named := map[string]bool{}
	for _, q := range out {
		named[q.Name] = true
	}
	var findings []model.Finding
	for _, q := range added {
		if named[q.Name] {
			findings = append(findings, model.Finding{Entity: "saved query:" + q.Name,
				Msg: fmt.Sprintf("gragas ships a query named %q, so the rulebook's row is not used: give it another name", q.Name)})
			continue
		}
		if !IsName(q.Name) {
			findings = append(findings, model.Finding{Entity: "saved query:" + q.Name,
				Msg: "a saved query is run by its name, which is a-z first, then a-z, 0-9 and hyphens: this one cannot be run, so give it another name"})
			continue
		}
		out = append(out, q)
	}
	slices.SortFunc(out, func(a, b Query) int { return strings.Compare(a.Name, b.Name) })
	return out, findings, nil
}

func read(data []byte) ([]Query, error) {
	r := jsonl.NewReader(bytes.NewReader(data))
	var out []Query
	for {
		var q Query
		if err := r.Next(&q); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, fmt.Errorf("read a row: %w", err)
		}
		out = append(out, q)
	}
}

// Run runs the query of set named name on rb, which takes one SELECT alone.
func Run(ctx context.Context, rb port.Rulebook, set []Query, name string, params ...any) (model.StoreRows, error) {
	i := slices.IndexFunc(set, func(q Query) bool { return q.Name == name })
	if i < 0 {
		return model.StoreRows{}, fmt.Errorf("%w: %q", ErrNoQuery, name)
	}
	got, err := rb.Select(ctx, set[i].SQL, params...)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("asking: run %q: %w", name, err)
	}
	return got, nil
}

// ForFiles answers the rules in force for paths, grouped by the scope that held,
// per file and per package. With all, the proposed rules are among them, in
// groups marked proposed; without it they are only counted. rb holds the
// project's facts and the views. No path is an empty answer.
func ForFiles(ctx context.Context, rb port.Rulebook, set []Query, paths []string, all bool) (answer.Grouped, error) {
	if len(paths) == 0 {
		return answer.Grouped{}, nil
	}
	files := port.Named{Name: model.QueryFiles, Value: paths}
	// The shipped row is asked for all, so that what is left out is counted.
	got, err := Run(ctx, rb, set, RulesForFiles, files, port.Named{Name: "all", Value: true})
	if err != nil {
		return answer.Grouped{}, err
	}
	rows := make([]answer.FileRule, 0, len(got.Rows))
	hidden := map[string]bool{}
	for _, r := range got.Rows {
		row, err := fileRule(r)
		if err != nil {
			return answer.Grouped{}, err
		}
		if row.Proposed && !all {
			hidden[row.Rule] = true
			continue
		}
		rows = append(rows, row)
	}
	known, err := rb.Select(ctx, "SELECT path FROM files WHERE list_contains($files, path)", files)
	if err != nil {
		return answer.Grouped{}, fmt.Errorf("asking: the project's files: %w", err)
	}
	var found []string
	for _, r := range known.Rows {
		p, ok := r[0].(string)
		if !ok {
			return answer.Grouped{}, fmt.Errorf("asking: a file's path is %T, not text", r[0])
		}
		found = append(found, p)
	}
	out, err := answer.ByScope(rows, paths, found)
	if err != nil {
		return answer.Grouped{}, fmt.Errorf("asking: group the rules: %w", err)
	}
	out.Hidden = len(hidden)
	return out, nil
}

// fileRule is one row of the rules-for-files query: path, rule, statement,
// scope, level, description, the scope's required tags, one a line,
// "proposed" for a proposed rule, and the paths and the reason of each
// exemption by path that the rule holds beside it, one a line and in step.
func fileRule(r []any) (answer.FileRule, error) {
	var text [10]string
	if len(r) != len(text) {
		return answer.FileRule{}, fmt.Errorf("asking: a row of %s holds %d cells, not %d", RulesForFiles, len(r), len(text))
	}
	for i, c := range r {
		s, ok := c.(string)
		if !ok {
			return answer.FileRule{}, fmt.Errorf("asking: cell %d of %s is %T, not text", i+1, RulesForFiles, c)
		}
		text[i] = s
	}
	out := answer.FileRule{Path: text[0], Rule: text[1], Text: text[2], Scope: text[3], Level: answer.Package, Description: text[5]}
	if text[4] == "file" {
		out.Level = answer.File
	}
	if text[6] != "" {
		out.Tags = strings.Split(text[6], "\n")
	}
	out.Proposed = text[7] != ""
	if text[8] != "" {
		paths, reasons := strings.Split(text[8], "\n"), strings.Split(text[9], "\n")
		if len(paths) != len(reasons) {
			return answer.FileRule{}, fmt.Errorf("asking: %s gives %d exemptions and %d reasons", RulesForFiles, len(paths), len(reasons))
		}
		for i := range paths {
			out.Except = append(out.Except, answer.Exemption{Paths: paths[i], Reason: reasons[i]})
		}
	}
	return out, nil
}
