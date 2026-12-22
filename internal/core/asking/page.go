package asking

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/port"
)

// PageQueriesFile is the path, among the program's assets, of the queries the
// explorer's page reads its rows from. They are the program's own: no rulebook
// adds to them and `gragas query` does not list them.
const PageQueriesFile = "queries/page_queries.jsonl"

// PageRows runs each query of the page queries' file on rb and answers its rows
// by the query's name. A cell with no value is refused: a page query says what
// stands for none.
func PageRows(ctx context.Context, rb port.Rulebook, queries []byte) (map[string][]map[string]any, error) {
	set, err := read(queries)
	if err != nil {
		return nil, fmt.Errorf("asking: the page queries: %w", err)
	}
	byName := map[string][]map[string]any{}
	for _, q := range set {
		got, err := rb.Select(ctx, q.SQL)
		if err != nil {
			return nil, fmt.Errorf("asking: run the page query %q: %w", q.Name, err)
		}
		rows := make([]map[string]any, 0, len(got.Rows))
		for _, r := range got.Rows {
			row := map[string]any{}
			for i, column := range got.Columns {
				if r[i] == nil {
					return nil, fmt.Errorf("asking: the page query %q gives no value in the column %q", q.Name, column)
				}
				row[column] = r[i]
			}
			rows = append(rows, row)
		}
		byName[q.Name] = rows
	}
	return byName, nil
}
