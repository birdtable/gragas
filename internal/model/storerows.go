package model

// StoreRows is what a read of the store answers: the names of the columns, and
// each row's cells in their order. A cell is nil, a string, an int64, a
// float64 or a bool, and nothing an adapter's driver names: a core that reads
// a cell asserts one of these five.
type StoreRows struct {
	Columns []string
	Rows    [][]any
}
