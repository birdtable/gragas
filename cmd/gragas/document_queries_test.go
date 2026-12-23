package main

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestADocumentIsReadInSteps: the shipped queries answer a document with its
// size and tags, then its sections with their sizes, then one section's text,
// which no other of the three holds.
func TestADocumentIsReadInSteps(t *testing.T) {
	t.Parallel()
	book := append(factsBook(),
		rowsFile("sources",
			`{"source_id":"guide","kind":"guide","title":"A guide","locator":"https://example.com/guide"}`),
		rowsFile("documents",
			`{"document_id":"errors","source_id":"guide","title":"Errors"}`),
		rowsFile("document_sections",
			`{"document_id":"errors","n":2,"heading":"Exit","body":"ççççç"}`,
			`{"document_id":"errors","n":1,"heading":"Wrap","body":"wrap it"}`),
		rowsFile("document_tags",
			`{"document_id":"errors","tag_id":"language:go"}`))
	rb, err := store.New(contract.TableFiles(), nil).Load(t.Context(), contract.Tables(), nil, nil, book)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	assets := testWorld(t, nil, config.Config{}).Assets
	named := func(name string, value any) any { return sql.Named(name, value) }
	for _, c := range []struct {
		query  string
		params []any
		want   [][]any
	}{
		{"document", []any{named("name", "errors")}, [][]any{{"errors", "Errors", int64(6), "language:go"}}},
		{"sections", []any{named("name", "errors")}, [][]any{{int64(1), "Wrap", int64(3)}, {int64(2), "Exit", int64(3)}}},
		{"section", []any{named("name", "errors"), named("n", "2")}, [][]any{{int64(2), "Exit", "ççççç"}}},
		{"document", []any{named("name", "no-such")}, nil},
	} {
		got, err := coreapi.RunSaved(t.Context(), assets, rb, []model.StoreFile{}, c.query, c.params...)
		if err != nil {
			t.Errorf("%s %v: %v", c.query, c.params, err)
			continue
		}
		if len(got.Rows) != len(c.want) || (len(c.want) != 0 && !reflect.DeepEqual(got.Rows, c.want)) {
			t.Errorf("%s %v = %#v, want %#v", c.query, c.params, got.Rows, c.want)
		}
	}
}
