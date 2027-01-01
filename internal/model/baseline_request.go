package model

// CountReport is what gragas baseline is asked to count.
type CountReport struct {
	// Dir and Name are the report's folder, absolute, and its name in it.
	Dir, Name string
	// Tool is the tool that wrote the report, "" when one plugin alone reads
	// reports.
	Tool string
	// NewRules takes in the findings of rules the record holds none of, and
	// Moved those in a file the record holds none of.
	NewRules, Moved bool
	// Owner, Ticket and ZeroBy are the way out of the findings of each rule
	// that has none: all three, or none.
	Owner, Ticket, ZeroBy string
}
