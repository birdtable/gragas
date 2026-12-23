package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The explorer's tests run the engine's saved queries on DuckDB's browser build.
// Their node test and this one read the same table files, the same views from the
// generated module and the same expected rows, so the two engines cannot answer
// the shared SQL differently without one of them red. That the module holds the
// engine's views is gragas-generate --check's to say. The test lives here, where
// the store adapter and the operations meet.

type sharedCase struct {
	Query  string                     `json:"query"`
	Params map[string]json.RawMessage `json:"params"`
	// Unordered is that the query says no order: its rows are read by their
	// first cell.
	Unordered bool             `json:"unordered"`
	Rows      []map[string]any `json:"rows"`
}

// sharedParams are the values of a case, each under its name: a truth, a text
// or a list of texts.
func sharedParams(t *testing.T, given map[string]json.RawMessage) []any {
	t.Helper()
	var out []any
	for _, name := range slices.Sorted(maps.Keys(given)) {
		var truth bool
		var text string
		var list []string
		switch raw := given[name]; {
		case json.Unmarshal(raw, &truth) == nil:
			out = append(out, port.Named{Name: name, Value: truth})
		case json.Unmarshal(raw, &text) == nil:
			out = append(out, port.Named{Name: name, Value: text})
		case json.Unmarshal(raw, &list) == nil:
			out = append(out, port.Named{Name: name, Value: list})
		default:
			t.Fatalf("the value of %s is %s", name, raw)
		}
	}
	return out
}

// asExpected is rows as the expected rows are read: a count is a JSON number.
func asExpected(got model.StoreRows, unordered bool) []map[string]any {
	if unordered {
		slices.SortFunc(got.Rows, func(a, b []any) int { return strings.Compare(fmt.Sprint(a[0]), fmt.Sprint(b[0])) })
	}
	rows := make([]map[string]any, len(got.Rows))
	for i, r := range got.Rows {
		rows[i] = map[string]any{}
		for j, cell := range r {
			if n, ok := cell.(int64); ok {
				cell = float64(n)
			}
			rows[i][got.Columns[j]] = cell
		}
	}
	return rows
}

func sharedTestFolder() string {
	return filepath.Join("..", "..", "explorer", "packages", "core", "test")
}

func sharedSQLFolder() string {
	return filepath.Join(sharedTestFolder(), "fixtures", "shared-sql")
}

// sharedSQL is one view or query of the generated module.
type sharedSQL struct {
	Name string `json:"name"`
	SQL  string `json:"sql"`
}

// sharedArray reads the array the generated module exports as name, which is
// plain JSON.
func sharedArray(t *testing.T, name string) []sharedSQL {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(sharedTestFolder(), "shared-sql.gen.ts"))
	if err != nil {
		t.Fatalf("read the generated module: %v", err)
	}
	_, after, found := strings.Cut(string(raw), "export const "+name+":")
	_, after, assigned := strings.Cut(after, " = ")
	// the last array ends the file, each one before it a blank line
	array, _, _ := strings.Cut(after, ";\n\n")
	array = strings.TrimSuffix(strings.TrimSpace(array), ";")
	if !found || !assigned {
		t.Fatalf("the generated module holds no array of %s", name)
	}
	var out []sharedSQL
	if err := json.Unmarshal([]byte(array), &out); err != nil {
		t.Fatalf("read the %s: %v", name, err)
	}
	return out
}

func sharedCases(t *testing.T) []sharedCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(sharedSQLFolder(), "expected.json"))
	if err != nil {
		t.Fatalf("read the expected rows: %v", err)
	}
	var out []sharedCase
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("read the expected rows: %v", err)
	}
	return out
}

func sharedTableFiles(t *testing.T) []model.StoreFile {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(sharedSQLFolder(), "tables", "*.jsonl"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("list the table files = %v, %v; want some", paths, err)
	}
	var out []model.StoreFile
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read a table file: %v", err)
		}
		out = append(out, model.StoreFile{Name: filepath.Base(path), Data: data})
	}
	return out
}

// TestTheSharedQueriesGiveTheExplorersRowsOnTheEnginesStore runs every saved
// query of the generated module, which holds no query that reads a document,
// over the explorer's table files.
// Risk: a query or a view reads another way on the engine's DuckDB than on the
// browser's, and the explorer shows rules the command line does not.
func TestTheSharedQueriesGiveTheExplorersRowsOnTheEnginesStore(t *testing.T) {
	t.Parallel()
	cases := sharedCases(t)
	queries := sharedArray(t, "savedQueries")
	var asked, names []string
	for _, c := range cases {
		asked = append(asked, c.Query)
	}
	for _, q := range queries {
		names = append(names, q.Name)
	}
	slices.Sort(asked)
	slices.Sort(names)
	if !slices.Equal(asked, names) {
		t.Fatalf("the module holds %v, the expected rows ask %v: each query has its rows", names, asked)
	}
	var views []port.Definition
	for _, v := range sharedArray(t, "views") {
		views = append(views, port.Definition{Name: v.Name, Query: v.SQL})
	}
	named := contract.TableFiles()
	maps.Copy(named, contract.ProjectTableFiles())
	// binding_proofs says which rule a tool checks: no file of a rulebook.
	maps.Copy(named, contract.StandingTableFiles())
	// words is derived at a load, and here it is read from a file as the
	// browser's side reads it.
	named["words"] = "words.jsonl"
	files := sharedTableFiles(t)
	rb, err := hoststore.New(named, nil).Load(t.Context(), slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables()),
		contract.TableChecks(), views, files)
	if err != nil {
		t.Fatalf("load the table files: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	for _, c := range cases {
		// The SQL alone: what the engine does with find's rows is its own.
		at := slices.IndexFunc(queries, func(q sharedSQL) bool { return q.Name == c.Query })
		got, err := rb.Select(t.Context(), queries[at].SQL, sharedParams(t, c.Params)...)
		if err != nil {
			t.Fatalf("run %s: %v", c.Query, err)
		}
		if rows := asExpected(got, c.Unordered); !reflect.DeepEqual(rows, c.Rows) {
			t.Errorf("%s = %v, want %v", c.Query, rows, c.Rows)
		}
	}
}
