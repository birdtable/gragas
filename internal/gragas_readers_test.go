package internal

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestTheGragasRowsReadGolangciLintsFiles: a gragas row of the readers table
// reads golangci-lint's config, so its files are the golangci-lint row's, in
// its order.
// Planted failure: a gragas row whose files differ from golangci-lint's.
func TestTheGragasRowsReadGolangciLintsFiles(t *testing.T) {
	readers := yamlMap(t, filepath.Join("internal", "host", "assets", "audit", "readers.yaml"))
	var lint string
	for _, r := range ordered.Maps(readers.List("readers")) {
		if r.Str("tool") == "golangci-lint" {
			lint = fmt.Sprint(r.List("files"))
		}
	}
	rows := 0
	for _, r := range ordered.Maps(readers.List("readers")) {
		if r.Str("tool") != "gragas" {
			continue
		}
		rows++
		if files := fmt.Sprint(r.List("files")); files != lint {
			t.Errorf("the gragas %s row reads %s, and golangci-lint reads %s: it reads golangci-lint's config, so the lists are one", r.Str("kind"), files, lint)
		}
	}
	if rows == 0 {
		t.Fatal("the readers table has no gragas row")
	}
}

// yamlMap is the mapping of a YAML file of the repository.
func yamlMap(t *testing.T, rel string) *ordered.Map {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	v, err := ordered.ParseStrict(data)
	m, ok := v.(*ordered.Map)
	if err != nil || !ok {
		t.Fatalf("%s is no mapping: %v", rel, err)
	}
	return m
}
