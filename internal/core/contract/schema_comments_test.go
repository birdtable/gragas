package contract

import (
	"slices"
	"testing"

	"github.com/birdtable/go-sql/ddl"
)

// uncommented are the tables of ts with no Comment, and their columns with none,
// as "table" and "table.column".
func uncommented(ts []ddl.Table) []string {
	var out []string
	for _, tb := range ts {
		if tb.Comment == "" {
			out = append(out, tb.Name)
		}
		for _, c := range tb.Columns {
			if c.Comment == "" {
				out = append(out, tb.Name+"."+c.Name)
			}
		}
	}
	return out
}

// TestEveryTableAndColumnHasAComment: a comment per table and per column is
// its Comment field, which go-sql renders as COMMENT ON. A plant of a column
// with none and of a table with none is found as well.
// Risk: a column is added with no word on what it holds, and the published
// schema says nothing of it.
func TestEveryTableAndColumnHasAComment(t *testing.T) {
	t.Parallel()
	if got := uncommented(slices.Concat(Tables(), ProjectTables(), CopyTables())); len(got) != 0 {
		t.Errorf("no comment on: %v", got)
	}
	plant := []ddl.Table{{Name: "bare", Columns: []ddl.Column{{Name: "a", Comment: "said"}, {Name: "b"}}}}
	if got := uncommented(plant); !slices.Equal(got, []string{"bare", "bare.b"}) {
		t.Errorf("the plant has a table and a column with no comment, found %v", got)
	}
}
