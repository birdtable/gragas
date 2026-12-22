package publish

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/port"
)

// ErrBadTables is a store whose rows do not make a page.
var ErrBadTables = errors.New("the rulebook's tables do not make its pages")

// ask runs query and answers its rows as text, a NULL as "". The columns have
// to be the ones named.
func ask(ctx context.Context, rb port.Rulebook, table, query string, want ...string) ([][]string, error) {
	got, err := rb.Select(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", table, err)
	}
	if !slices.Equal(got.Columns, want) {
		return nil, fmt.Errorf("%w: %s answered the columns %v, want %v", ErrBadTables, table, got.Columns, want)
	}
	rows := make([][]string, len(got.Rows))
	for i, r := range got.Rows {
		if len(r) != len(want) {
			return nil, fmt.Errorf("%w: %s row %d has %d cells, want %d", ErrBadTables, table, i+1, len(r), len(want))
		}
		rows[i] = make([]string, len(want))
		for j, name := range want {
			switch v := r[j].(type) {
			case nil:
			case string:
				rows[i][j] = v
			default:
				return nil, fmt.Errorf("%w: %s row %d has %T in %s, want text", ErrBadTables, table, i+1, v, name)
			}
		}
	}
	return rows, nil
}
