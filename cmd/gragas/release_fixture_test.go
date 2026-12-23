package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// releaseFixture is a release folder as `gragas release` lays out its table
// files: <out>/<version>/<table>.jsonl.
const releaseFixture = "../../internal/core/release/testdata/folder/1.0.0"

// TestReleaseFixtureLoadsWithARuleForAFileAndOneForAPackage: the fixture's
// table files pass what validate holds a rulebook to, and one of its rules is
// reached by a file's own tags, the other by the tags of the file's package.
// Risk: a reader of a release is built against files gragas refuses, or against
// ones that only ever reach a file one way.
func TestReleaseFixtureLoadsWithARuleForAFileAndOneForAPackage(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(releaseFixture)
	if err != nil {
		t.Fatal(err)
	}
	var files []model.StoreFile
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(releaseFixture, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, model.StoreFile{Name: e.Name(), Data: data})
	}
	store := hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	if err := coreapi.ValidateRulebook(t.Context(), store, files); err != nil {
		t.Fatal(err)
	}
	rb, err := store.Load(t.Context(), contract.Tables(), nil, nil, files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	// A tag a path matcher gives is a file's own; any other is its package's.
	got, err := rb.Select(t.Context(), `SELECT r.rule_id, bool_or(m.matcher_kind = 'path') AS is_file
FROM rule_scopes r JOIN scope_tags s USING (scope_id) JOIN tag_matchers m USING (tag_id)
GROUP BY r.rule_id ORDER BY r.rule_id`)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]any{{"go.errors.1", true}, {"go.server.1", false}}
	if !reflect.DeepEqual(got.Rows, want) {
		t.Errorf("rules and whether their scope is judged by file: %v, want %v", got.Rows, want)
	}
}
