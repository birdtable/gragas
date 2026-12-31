package coreapi

import (
	"errors"
	"io/fs"
)

// linkPath is the path of the link an error matching port.ErrLinked names, or
// file when it names none.
func linkPath(err error, file string) string {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Path
	}
	return file
}
