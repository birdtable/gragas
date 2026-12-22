package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// drawnColumns are, for each view, the row sets it draws and their columns.
type drawnColumns map[string]map[string][]string

// lacking names each column a view draws that the row set does not hold.
func lacking(drawn drawnColumns, held map[string][]string) []string {
	var out []string
	for _, view := range slices.Sorted(maps.Keys(drawn)) {
		for _, set := range slices.Sorted(maps.Keys(drawn[view])) {
			for _, column := range drawn[view][set] {
				if !slices.Contains(held[set], column) {
					out = append(out, fmt.Sprintf("%s: %s.%s", view, set, column))
				}
			}
		}
	}
	return out
}

func atlasColumns(t *testing.T) drawnColumns {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "explorer", "conformance", "atlas.json"))
	if err != nil {
		t.Fatal(err)
	}
	var atlas struct {
		Views []struct {
			View string              `json:"view"`
			Data map[string][]string `json:"data"`
		} `json:"views"`
	}
	if err := json.Unmarshal(data, &atlas); err != nil {
		t.Fatal(err)
	}
	out := drawnColumns{}
	for _, v := range atlas.Views {
		if len(v.Data) == 0 {
			t.Errorf("the atlas lists no column for the view %s", v.View)
		}
		out[v.View] = v.Data
	}
	return out
}

// TestTheViewsColumnsAreInThePageRows: risk: a column is taken out of a table
// or a page query, and a view that draws it says nothing.
func TestTheViewsColumnsAreInThePageRows(t *testing.T) {
	t.Parallel()
	rb := pageRulebook(t, "")
	queries, err := assets.New().Read("queries/page_queries.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	held := map[string][]string{}
	decoder := json.NewDecoder(bytes.NewReader(queries))
	for decoder.More() {
		var q struct {
			Name string `json:"name"`
			SQL  string `json:"sql"`
		}
		if err := decoder.Decode(&q); err != nil {
			t.Fatal(err)
		}
		// The columns are the answer's own, so a set with no row has them too.
		got, err := rb.Select(t.Context(), q.SQL)
		if err != nil {
			t.Fatalf("run the page query %q: %v", q.Name, err)
		}
		held[q.Name] = got.Columns
	}
	// "not-checked" is no query's: its columns are those of a row the program writes.
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	uncounted, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), nil, model.PageStanding{Trials: model.Trials{NotCounted: "a reason"}})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() { _ = uncounted.Close() })
	doc, err := coreapi.PageRows(t.Context(), assets.New(), uncounted, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	var written struct {
		Rows map[string]json.RawMessage `json:"rows"`
	}
	var unchecked []map[string]any
	if err := json.Unmarshal(doc, &written); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(written.Rows["not-checked"], &unchecked); err != nil || len(unchecked) != 1 {
		t.Fatalf("not-checked: %v, %v", unchecked, err)
	}
	held["not-checked"] = slices.Collect(maps.Keys(unchecked[0]))

	for _, missing := range lacking(atlasColumns(t), held) {
		t.Errorf("a view draws a column the page rows lack: %s", missing)
	}
	planted := lacking(drawnColumns{"v": {"rules": {"id", "planted"}}}, held)
	if !slices.Equal(planted, []string{"v: rules.planted"}) {
		t.Errorf("a planted missing column reads as %q", planted)
	}
}
