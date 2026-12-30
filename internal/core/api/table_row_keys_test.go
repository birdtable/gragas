package coreapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestATableRowWithAKeyThatWouldBeDroppedIsRefused: a load refuses a row of a
// table file that holds a key no column takes, a key named twice or a key in
// another letter case, by the file and the line, and does not quote a key of
// the file's own. Risk: the store takes the row without the key, or keeps one
// of two, so that who reads checkers.jsonl and the store read different
// publishers.
func TestATableRowWithAKeyThatWouldBeDroppedIsRefused(t *testing.T) {
	t.Parallel()
	const row = `{"name":"go-analyzers","tool":"golangci-lint","publisher":"alex","licence":"MIT","tests":"wrap_test.go"}`
	for _, c := range []struct{ name, file, data, says string }{
		{"an unknown key", "checkers.jsonl", strings.Replace(row, `"tests":`, `"reviewed-by":"bo","tests":`, 1), "row 3 of checkers.jsonl: it holds a key no column takes"},
		{"a key twice", "checkers.jsonl", strings.Replace(row, `"tests":`, `"publisher":"bo","tests":`, 1), "row 3 of checkers.jsonl: it is not read: canon: duplicate key"},
		{"another letter case", "checkers.jsonl", strings.Replace(row, `"publisher":`, `"Publisher":`, 1), "row 3 of checkers.jsonl: it holds publisher in another letter case"},
		{"no object", "checkers.jsonl", `null`, "row 3 of checkers.jsonl: it is no JSON object"},
		{"another table's file", "tags.jsonl", `{"tag_id":"a","colour":"red"}`, "row 3 of tags.jsonl: it holds a key no column takes"},
		{"an alias of a tag", "tags.jsonl", `{"tag_id":"a","aliases":["b"]}`, "row 3 of tags.jsonl: it holds a key no column takes"},
		{"an alias of a rule", "rules.jsonl", `{"rule_id":"go.errors.2","aliases":["go.errors.1"]}`, "row 3 of rules.jsonl: it holds a key no column takes"},
	} {
		// no store is seeded: a load that reaches it fails the test
		_, err := loadTables(context.Background(), porttest.NewWorld(t).Ports().Store, []model.StoreFile{{Name: c.file, Data: []byte(row0(c.file) + "\n\n" + c.data + "\n")}})
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: loadTables = %v, want the rulebook refused: %s", c.name, err, c.says)
			continue
		}
		if strings.Contains(err.Error(), "reviewed-by") || strings.Contains(err.Error(), "colour") {
			t.Errorf("%s: loadTables = %v, want no key of the file quoted", c.name, err)
		}
	}
}

// row0 is a first row the file takes. An empty line follows it, so that the
// refused row is named by its line and not by its place among the rows.
func row0(file string) string {
	switch file {
	case "tags.jsonl":
		return `{"tag_id":"z"}`
	case "rules.jsonl":
		return `{"rule_id":"go.errors.1"}`
	}
	return `{"name":"first","tool":"eslint","publisher":"alex","licence":"MIT"}`
}
