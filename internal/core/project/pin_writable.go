package project

import (
	"bytes"
	"errors"

	"github.com/birdtable/gragas/internal/ordered"
)

// PinWritable refuses a pin that holds text and is not one JSON object, or
// names a member twice: a writer would lay out another one and lose what it
// holds. No file and an empty one are written.
func PinWritable(file string, data []byte) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	doc, line, err := ordered.ParseJSON(data)
	const way = ", so it is not written over: mend that line, or take the file away to have a new one"
	switch {
	case errors.Is(err, ordered.ErrDuplicateName):
		return &FileError{finding(file, line, "names a member twice (%v)"+way, readError{err})}
	case err != nil:
		return &FileError{finding(file, line, "is not one JSON object (%v)"+way, readError{err})}
	}
	if _, ok := doc.(*ordered.Map); !ok {
		return &FileError{finding(file, 1, "is not a JSON object"+way)}
	}
	return nil
}
