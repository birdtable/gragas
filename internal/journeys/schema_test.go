package journeys

import (
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestTheSchemaGoldens: schema in a folder that holds no rulebook and no
// project, against its goldens (cli.look.8): every table with where it comes
// from, one table's columns at 80 and at 40 columns, one table as a document,
// and a table that is not there, with those that are. Each golden is new and is
// read by a person in the diff before it lands (tests.generated.5).
// Risk: a person writes a query from a list that lacks a table or a column, or
// is told a name is wrong and not which names are right.
func TestTheSchemaGoldens(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	for _, c := range []struct {
		golden, columns string
		code            int
		args            []string
	}{
		{"schema-tables-80", "80", 0, []string{"schema"}},
		{"schema-one-table-80", "80", 0, []string{"schema", "rules"}},
		{"schema-one-table-40", "40", 0, []string{"schema", "tags"}},
		{"schema-json-80", "80", 0, []string{"schema", "files", "--json"}},
		{"schema-usage-80", "80", 2, []string{"schema", "ruls"}},
	} {
		r := run(t, dir, map[string]string{"COLUMNS": c.columns}, c.args...)
		if r.code != c.code {
			t.Errorf("%s: exit %d, want %d\n%s%s", c.golden, r.code, c.code, r.stdout, r.stderr)
		}
		uitest.Golden(t, c.golden, transcript(c.args, r))
	}
}
