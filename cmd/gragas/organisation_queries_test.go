package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The organisation's documented queries (docs/organisation) read the relation
// project_holds, one row a project, and may join a shared view. The test lives here,
// where the store adapter and the operations meet: it hands the store the
// published tables, the operations' standing views and two fixture holds files
// as the bytes of project_holds.jsonl, so the store opens no path, and runs each file's
// text with its rows asserted.

// viewsSeen keeps the views an operation hands the store on a load.
type viewsSeen struct {
	port.Store
	views *[]port.Definition
}

func (s viewsSeen) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, views []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	*s.views = views
	return s.Store.Load(ctx, tables, checks, views, files)
}

// standingViews are the views a validate loads, read from the operation
// itself, so the queries are run over the ones the product has.
func standingViews(t *testing.T) []port.Definition {
	t.Helper()
	var views []port.Definition
	if err := coreapi.ValidateRulebook(t.Context(), viewsSeen{hoststore.New(contract.TableFiles(), nil), &views}, nil); err != nil {
		t.Fatalf("validate an empty rulebook: %v", err)
	}
	return views
}

// holdsFile is project_holds.jsonl from the two fixture holds files, one row
// each.
func holdsFile(t *testing.T) model.StoreFile {
	t.Helper()
	var out bytes.Buffer
	for _, project := range []string{"clean", "weakened"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "core", "link", "testdata", "organisation", project, "holds.json"))
		if err != nil {
			t.Fatalf("read the %s fixture: %v", project, err)
		}
		// a file of the first contract 3, so each query runs on one
		if !bytes.Contains(raw, []byte(`"contract":"3.0"`)) {
			t.Fatalf("the %s fixture is not of contract 3.0", project)
		}
		var body bytes.Buffer
		if err := json.Compact(&body, raw); err != nil {
			t.Fatalf("make the %s row: %v", project, err)
		}
		fmt.Fprintf(&out, "{\"project\":%q,\"body\":%s}\n", project, body.Bytes())
	}
	return model.StoreFile{Name: contract.TableFiles()["project_holds"], Data: out.Bytes()}
}

// organisationFiles are the holds files and the two rules the weakened project
// leaves open, both active, so rules_in_force lists them.
func organisationFiles(t *testing.T) []model.StoreFile {
	t.Helper()
	rule := `{"rule_id":"go.errors.1","statement":"wrap an error with its cause","strength":"must","status":"active","origin":"authored"}` + "\n"
	dropped := `{"rule_id":"web.forms.2","statement":"label every form field","strength":"must","status":"active","origin":"authored"}` + "\n"
	return []model.StoreFile{holdsFile(t), {Name: contract.TableFiles()["rules"], Data: []byte(rule + dropped)}}
}

func queryText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "organisation", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

// TestEachOrganisationQueryReturnsItsDocumentedRowsOverTwoProjects runs
// every file of docs/organisation through the Store port, loaded with the
// published tables, the standing views and two holds files.
// Risk: a query drifts from the holds file's form or from the views, and the
// organisation reads a wrong count with no test to say so.
func TestEachOrganisationQueryReturnsItsDocumentedRowsOverTwoProjects(t *testing.T) {
	t.Parallel()
	cases := []struct {
		file string
		want model.StoreRows
	}{
		{"waivers-by-end.sql", model.StoreRows{
			Columns: []string{"project", "rule", "until"},
			Rows: [][]any{
				{"weakened", "go.errors.1", "2026-12-31"},
				{"clean", "go.errors.1", "2027-06-30"},
			}}},
		{"unheld-rules.sql", model.StoreRows{
			Columns: []string{"project", "rule", "why"},
			Rows: [][]any{
				{"weakened", "go.errors.1", "the rulebook has no check for it"},
				{"weakened", "web.forms.2", "it could not be compared"},
			},
		}},
	}
	var asked []string
	for _, c := range cases {
		asked = append(asked, c.file)
	}
	slices.Sort(asked)
	kept, err := filepath.Glob(filepath.Join("..", "..", "docs", "organisation", "*.sql"))
	if err != nil {
		t.Fatalf("list the queries: %v", err)
	}
	for i := range kept {
		kept[i] = filepath.Base(kept[i])
	}
	if !slices.Equal(asked, kept) {
		t.Fatalf("docs/organisation holds %v, the cases here ask %v: each query has its rows", kept, asked)
	}
	views := standingViews(t)
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			t.Parallel()
			rb, err := hoststore.New(storeFiles(), nil).Load(t.Context(), append(contract.Tables(), contract.StandingTables()...), contract.TableChecks(), views, organisationFiles(t))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			defer rb.Close()
			got, err := rb.Select(t.Context(), queryText(t, c.file))
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("%s = %v, %v; want %v", c.file, got, err, c.want)
			}
		})
	}
}
