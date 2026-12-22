package model

// LinkedError is the error a tree's Within answers for a path whose last part is
// a link: it matches Err, and carries where the link leads, so that no caller
// reads it from the text.
type LinkedError struct {
	// To is where the link leads, slash-separated and relative to the root.
	To string
	// Err is the port's error for such a path.
	Err error
}

func (e *LinkedError) Error() string { return e.Err.Error() + " to " + e.To }

// Unwrap makes the error match Err.
func (e *LinkedError) Unwrap() error { return e.Err }
