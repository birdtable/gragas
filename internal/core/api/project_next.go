package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// InRulebook is why a folder that holds a rulebook is made no project, as init
// and an upgrade both say it: check reads the rulebook there and never a pin,
// so a pin init wrote would be one upgrade follows and check does not.
const InRulebook = "this folder holds a rulebook, and gragas check reads no project's pin here: a project's pin belongs in a folder that holds no rulebook"

// notByInit is err, but in a folder that holds a rulebook, where err would send
// a person to init, the stop that says why init sets no project up there.
func (ua UpgradeAsk) notByInit(err error) error {
	if !ua.InRulebook {
		return err
	}
	_, old := errors.AsType[*project.OldPin](err)
	stop, stopped := errors.AsType[*upgradeStop](err)
	none, missing := errors.AsType[*project.NotReady](err)
	if old || stopped && stop.hint == project.InitLine || missing && none.Next == project.InitLine {
		return notReadyUpgrade(toType("gragas validate"), "%s", InRulebook)
	}
	return err
}

// OldPin is the refusal of the pin left in YAML that holds in the folder
// start, as check ends on it, and nil where no such pin does.
func OldPin(p port.Ports, namesFile, start string) error {
	_, err := loadPin(p, namesFile, start, projectPinPath)
	if _, ok := errors.AsType[*project.OldPin](err); ok {
		return projectNotReady(err)
	}
	return nil
}

// OldPinNext is ProjectNext for a pin left in YAML, and "" for any other err.
func OldPinNext(err error, again string, line func([]string) (string, error)) string {
	if _, ok := errors.AsType[*project.OldPin](err); ok {
		return ProjectNext(err, again, line)
	}
	return ""
}

// ProjectNext is the line to type after a project run ended not ready on
// err, a pin that did not load, or "" when err is not one: for a cached copy
// that is not its release (*project.CopyRefused), copyHint's line, since no
// edit of the pin mends a copy that changed; for a pin refused otherwise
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
	if in, ok := errors.AsType[*project.InNested](err); ok {
		if typed, lerr := line(in.Line); lerr == nil {
			return typed
		}
	}
	if next, ok := copyHint(err); ok {
		return next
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
