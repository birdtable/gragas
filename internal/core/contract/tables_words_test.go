package contract

import (
	"os"
	"slices"
	"testing"

	"github.com/birdtable/go-sql/ddl"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestTheCopyTablesAreHeldByTheirGoldens: the word table's statements in each
// dialect are the bytes of their golden files, as the published tables' are.
// Risk: the word table changes and no review sees the statements the copy runs.
func TestTheCopyTablesAreHeldByTheirGoldens(t *testing.T) {
	t.Parallel()
	files, err := ddl.Goldens(CopyTables())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("testdata/copy_tables", 0o750); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		configtest.Golden(t, "copy_tables/"+name, []byte(content))
	}
	if err := ddl.CheckGoldens(os.DirFS("testdata/copy_tables"), CopyTables()); err != nil {
		t.Error(err)
	}
}

// TestACopyTableIsNoPublishedFileAndNoReservedWord: the word table is no
// published table, so TableFiles names no file for it and a rulebook carries
// none; it names nothing DuckDB reserves, and each column has a comment.
// Risk: the word table slips into Tables and a rulebook is asked for a words
// file, or a column is unexplained.
func TestACopyTableIsNoPublishedFileAndNoReservedWord(t *testing.T) {
	t.Parallel()
	files := TableFiles()
	for _, tb := range CopyTables() {
		if slices.Contains(declared(), tb.Name) {
			t.Errorf("copy table %s is also a published table", tb.Name)
		}
		if f, ok := files[tb.Name]; ok {
			t.Errorf("copy table %s has a published file %s", tb.Name, f)
		}
	}
	if got := reservedNames(CopyTables()); len(got) != 0 {
		t.Errorf("the copy tables name %v, which DuckDB reserves", got)
	}
	if got := uncommented(CopyTables()); len(got) != 0 {
		t.Errorf("no comment on: %v", got)
	}
}
