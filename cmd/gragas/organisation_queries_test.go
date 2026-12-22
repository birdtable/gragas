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
// reports, one row a project, and join a shared view. The test lives here,
// where the store adapter and the operations meet: it hands the store the
// published tables, the operations' standing views and two fixture reports as
// the bytes of reports.jsonl, so the store opens no path, and runs each file's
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

// reportsFile is reports.jsonl from the two fixture reports, one row each.
func reportsFile(t *testing.T) model.StoreFile {
	t.Helper()
	var out bytes.Buffer
	for _, project := range []string{"clean", "weakened"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "core", "link", "testdata", "organisation", project, "report.json"))
		if err != nil {
			t.Fatalf("read the %s fixture: %v", project, err)
		}
		var body bytes.Buffer
		if err := json.Compact(&body, raw); err != nil {
			t.Fatalf("make the %s row: %v", project, err)
		}
		fmt.Fprintf(&out, "{\"project\":%q,\"body\":%s}\n", project, body.Bytes())
	}
	return model.StoreFile{Name: contract.TableFiles()["reports"], Data: out.Bytes()}
}

// organisationFiles are the reports and the one rule the weakened report does
// not hold: go.errors.1 is active, so rules_in_force lists it.
func organisationFiles(t *testing.T) []model.StoreFile {
	t.Helper()
	rule := `{"rule_id":"go.errors.1","statement":"wrap an error with its cause","strength":"must","status":"active","origin":"authored"}` + "\n"
	dropped := `{"rule_id":"web.forms.2","statement":"label every form field","strength":"must","status":"active","origin":"authored"}` + "\n"
	return []model.StoreFile{reportsFile(t), {Name: contract.TableFiles()["rules"], Data: []byte(rule + dropped)}}
}

func queryText(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "organisation", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

// TestEachOrganisationQueryReturnsItsDocumentedRowsOverTwoReports runs every
// file of docs/organisation through the Store port, loaded with the published
// tables, the standing views and two reports.
// Risk: a query drifts from the report's contract or from the views, and the
// organisation reads a wrong count with no test to say so.
func TestEachOrganisationQueryReturnsItsDocumentedRowsOverTwoReports(t *testing.T) {
	t.Parallel()
	cases := []struct {
		file string
		want model.StoreRows
	}{
		{"drift-by-project.sql", model.StoreRows{
			Columns: []string{"project", "kind", "entries"},
			Rows: [][]any{
				{"weakened", "absent", int64(2)}, {"weakened", "edited copy", int64(1)},
				{"weakened", "unmapped", int64(1)}, {"weakened", "weaker", int64(1)},
			}}},
		{"waivers-by-age.sql", model.StoreRows{
			Columns: []string{"project", "rule", "slug", "age_days", "expires"},
			Rows: [][]any{
				{"weakened", "go.errors.1", "w-old-b", int64(104), "2026-10-01"},
				{"clean", "go.errors.1", "w-legacy-a", int64(5), "2027-06-30"},
			}}},
		{"unheld-rules.sql", model.StoreRows{
			Columns: []string{"project", "rule", "standing"},
			Rows:    [][]any{{"weakened", "go.errors.1", "enforced"}, {"weakened", "web.forms.2", "planned"}},
		}},
		{"standing-by-project.sql", model.StoreRows{
			Columns: []string{"project", "standing", "rules"},
			Rows: [][]any{
				{"clean", "advisory", int64(1)}, {"clean", "enforced", int64(2)}, {"clean", "planned", int64(9)},
				{"clean", "proposed", int64(1)}, {"clean", "retired", int64(1)}, {"clean", "reviewed", int64(1)},
				{"weakened", "advisory", int64(1)}, {"weakened", "enforced", int64(2)}, {"weakened", "planned", int64(9)},
				{"weakened", "proposed", int64(1)}, {"weakened", "retired", int64(1)}, {"weakened", "reviewed", int64(1)},
			}}},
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
