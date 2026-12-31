package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// releaseFixture is a release folder as `gragas release` lays out its files:
// <out>/<version>/ with rulebook.json, the rule files and the other tables.
const releaseFixture = "../../internal/core/release/testdata/folder/1.0.0"

// TestReleaseFixtureLoadsWithARuleForAFileAndOneForAPackage: the fixture's
// files pass what validate holds a rulebook to, and one of its rules is
// reached by a file's own tags, the other by the tags of the file's package.
// Risk: a reader of a release is built against files gragas refuses, or against
// ones that only ever reach a file one way.
func TestReleaseFixtureLoadsWithARuleForAFileAndOneForAPackage(t *testing.T) {
	t.Parallel()
	// the rule files' lines are one table's, and rulebook.json is one row
	names := contract.TableFiles()
	var files []model.StoreFile
	var lines []byte
	for _, e := range repotest.List(t, releaseFixture, "") {
		if e.Dir {
			continue
		}
		at, name := filepath.Join(releaseFixture, filepath.FromSlash(e.Path)), path.Base(e.Path)
		data, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case filepath.Base(filepath.Dir(at)) == "rules":
			lines = append(lines, data...)
		case name == "rulebook.json":
			var row bytes.Buffer
			if err := json.Compact(&row, data); err != nil {
				t.Fatal(err)
			}
			files = append(files, model.StoreFile{Name: names["rulebook_file"], Data: append(row.Bytes(), '\n')})
		default:
			files = append(files, model.StoreFile{Name: name, Data: data})
		}
	}
	files = append(files, model.StoreFile{Name: names["rule_lines"], Data: lines})
	store := hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	if err := coreapi.ValidateRulebook(t.Context(), store, files); err != nil {
		t.Fatal(err)
	}
	rb, err := store.Load(t.Context(), slices.Concat(contract.Tables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), nil, nil, files)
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
