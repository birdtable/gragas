package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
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
	Query  string              `json:"query"`
	Params []string            `json:"params"`
	Rows   []map[string]string `json:"rows"`
}

func sharedTestFolder() string {
	return filepath.Join("..", "..", "explorer", "packages", "core", "test")
}

func sharedSQLFolder() string {
	return filepath.Join(sharedTestFolder(), "fixtures", "shared-sql")
}

// sharedViews are the views of the generated module, whose array is plain JSON.
func sharedViews(t *testing.T) []port.Definition {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(sharedTestFolder(), "shared-sql.gen.ts"))
	if err != nil {
		t.Fatalf("read the generated module: %v", err)
	}
	_, after, found := strings.Cut(string(raw), "export const views:")
	_, after, assigned := strings.Cut(after, " = ")
	array, _, ended := strings.Cut(after, ";\n\n")
	if !found || !assigned || !ended {
		t.Fatal("the generated module holds no array of views")
	}
	var held []struct {
		Name string `json:"name"`
		SQL  string `json:"sql"`
	}
	if err := json.Unmarshal([]byte(array), &held); err != nil {
		t.Fatalf("read the views: %v", err)
	}
	var out []port.Definition
	for _, v := range held {
		out = append(out, port.Definition{Name: v.Name, Query: v.SQL})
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

// TestTheSharedQueriesGiveTheExplorersRowsOnTheEnginesStore runs every shipped
// saved query over the explorer's table files.
// Risk: a query or a view reads another way on the engine's DuckDB than on the
// browser's, and the explorer shows rules the command line does not.
func TestTheSharedQueriesGiveTheExplorersRowsOnTheEnginesStore(t *testing.T) {
	t.Parallel()
	cases := sharedCases(t)
	shipped, _, err := coreapi.SavedQueries(assets.New(), nil)
	if err != nil {
		t.Fatalf("the shipped queries: %v", err)
	}
	var asked, names []string
	for _, c := range cases {
		asked = append(asked, c.Query)
	}
	for _, q := range shipped {
		names = append(names, q.Name)
	}
	slices.Sort(asked)
	if !slices.Equal(asked, names) {
		t.Fatalf("gragas ships %v, the expected rows ask %v: each query has its rows", names, asked)
	}
	named := contract.TableFiles()
	maps.Copy(named, contract.ProjectTableFiles())
	maps.Copy(named, contract.StandingTableFiles())
	files := sharedTableFiles(t)
	rb, err := hoststore.New(named, nil).Load(t.Context(), slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables()),
		contract.TableChecks(), sharedViews(t), files)
	if err != nil {
		t.Fatalf("load the table files: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	for _, c := range cases {
		params := make([]any, len(c.Params))
		for i, p := range c.Params {
			params[i] = p
		}
		got, err := coreapi.RunSaved(t.Context(), assets.New(), rb, nil, c.Query, params...)
		if err != nil {
			t.Fatalf("run %s: %v", c.Query, err)
		}
		var rows []map[string]string
		for _, r := range got.Rows {
			row := map[string]string{}
			for i, cell := range r {
				text, ok := cell.(string)
				if !ok {
					t.Fatalf("%s: the column %s is %T, not text", c.Query, got.Columns[i], cell)
				}
				row[got.Columns[i]] = text
			}
			rows = append(rows, row)
		}
		if !reflect.DeepEqual(rows, c.Rows) {
			t.Errorf("%s = %v, want %v", c.Query, rows, c.Rows)
		}
	}
}
