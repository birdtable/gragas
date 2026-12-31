package model

// Choice is one row of a menu: what it is called, what it does and the value
// picking it answers. Gap puts a blank line under the row, to separate one
// group of rows from the next.
type Choice struct {
	Label, Blurb, Value string
	Gap                 bool
}

// PickOutcome is how a menu ended.
type PickOutcome int

const (
	// PickNotAsked is a menu that was not shown: nobody to ask, or no choices.
	// It is the zero value, so an outcome nobody set is no answer.
	PickNotAsked PickOutcome = iota
	// PickBackedOut is a menu a person left without picking, which is an
	// answer and says nothing.
	PickBackedOut
	// PickFailed is a menu that could not be shown or read; the Terminal has
	// said why.
	PickFailed
	// PickAnswered is a row picked.
	PickAnswered
)
