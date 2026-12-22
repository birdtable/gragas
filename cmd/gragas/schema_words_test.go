package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
)

// TestNoTableOrColumnIsAWordTheStoreReserves: no name is one, against the
// engine's own list, read through the store that loads the tables. The contract context's
// test holds the same names to a list written there.
// Risk: the engine is raised and reserves a word a table or a column is named
// by, which the written list does not know.
func TestNoTableOrColumnIsAWordTheStoreReserves(t *testing.T) {
	t.Parallel()
	tables := append(contract.Tables(), contract.ProjectTables()...)
	rb, err := store.New(contract.TableFiles(), nil).Load(t.Context(), contract.Tables(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	rows, err := rb.Select(t.Context(), "SELECT keyword_name FROM duckdb_keywords() WHERE keyword_category IN ('reserved', 'type_function')")
	if err != nil {
		t.Fatal(err)
	}
	var words []string
	for _, row := range rows.Rows {
		word, ok := row[0].(string)
		if !ok {
			t.Fatalf("a keyword is %T, want a string", row[0])
		}
		words = append(words, word)
	}
	// where is reserved in every SQL: a list without it was not read.
	if !slices.Contains(words, "where") {
		t.Fatalf("the store's reserved words are %v", words)
	}
	for _, tb := range tables {
		if slices.Contains(words, tb.Name) {
			t.Errorf("the table %s is a word the store reserves", tb.Name)
		}
		for _, c := range tb.Columns {
			if slices.Contains(words, c.Name) {
				t.Errorf("the column %s.%s is a word the store reserves", tb.Name, c.Name)
			}
		}
	}
}
