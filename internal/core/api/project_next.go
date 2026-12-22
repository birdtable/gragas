package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
)

// ProjectNext is the line to type after a project run ended not ready on
// err, a pin that did not load, or "" when err is not one: for a pin refused
// (*project.PinError), the edit at the pin's file and line, then again, the
// run to type once the pin is mended; for a pin newer than this gragas reads
// (*project.PinNotReady), the gragas to install; for a project not there to
// load (*project.NotReady), the line that cures it, init or fetch, when one
// does. A pin left in YAML (*project.OldPin) gets the init line filled from
// it, written by line, the caller's line maker, when it holds enough for one.
// The caller keeps its own line for "".
func ProjectNext(err error, again string, line func([]string) (string, error)) string {
	if old, ok := errors.AsType[*project.OldPin](err); ok && old.Init != nil {
		// a value no line of this shell carries leaves the edit below
		if typed, lerr := line(old.Init); lerr == nil {
			return typed
		}
	}
	if pe, ok := errors.AsType[*project.PinError](err); ok {
		at := pe.Path
		if pe.Line > 0 {
			at = fmt.Sprintf("%s:%d", pe.Path, pe.Line)
		}
		return fmt.Sprintf("edit %s, then run %s", at, again)
	}
	if pn, ok := errors.AsType[*project.PinNotReady](err); ok {
		return fmt.Sprintf("install a gragas that reads pin format %d", pn.Found)
	}
	if nr, ok := errors.AsType[*project.NotReady](err); ok {
		return nr.Next
	}
	return ""
}
