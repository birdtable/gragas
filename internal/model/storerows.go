package model

import "fmt"

// StoreRows is what a read of the store answers: the names of the columns, and
// each row's cells in their order. A cell is nil, a string, an int64, a
// float64 or a bool, and nothing an adapter's driver names: a core that reads
// a cell asserts one of these five. Check says whether a value holds to that.
type StoreRows struct {
	Columns []string
	Rows    [][]any
}

// Check answers nil when every row has a cell for each column and every cell
// is nil, a string, an int64, a float64 or a bool; otherwise an error naming
// the first row and cell that is not, and its type. A []byte, a time.Time and
// an int are refused: a driver's own types never cross the port.
func (r StoreRows) Check() error {
	for i, row := range r.Rows {
		if len(row) != len(r.Columns) {
			return fmt.Errorf("row %d has %d cells for %d columns", i, len(row), len(r.Columns))
		}
		for j, c := range row {
			switch c.(type) {
			case nil, string, int64, float64, bool:
			default:
				return fmt.Errorf("row %d, cell %d is a %T: a cell is nil, a string, an int64, a float64 or a bool", i, j, c)
			}
		}
	}
	return nil
}
