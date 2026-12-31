package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinAnew is the way out of a pin with no rulebooks member.
const pinAnew = "set the project up anew, in this order. " + project.PinAnew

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
	stop, stopped := errors.AsType[*upgradeStop](err)
	none, missing := errors.AsType[*project.NotReady](err)
	if stopped && (stop.hint == project.InitLine || errors.Is(err, errNoLock)) || missing && none.Next == project.InitLine {
		return notReadyUpgrade(toType("gragas validate"), "%s", InRulebook)
	}
	return err
}

// ProjectNext is the line to type after a project run ended not ready on
// err, a pin that did not load, or "" when err is not one: for a cached copy
// that is not its release (*project.CopyRefused), copyHint's line, since no
// edit of the pin mends a copy that changed; for a pin with no rulebooks member
// (*project.RulebooksMissing), pinAnew; for a changed list of rulebooks
// (*project.ListRefused), project.UpgradeLine; for a pin refused otherwise
// (*project.PinError), the edit at the pin's file and line, then again, the
// run to type once the pin is mended; for a pin newer than this gragas reads
// (*project.PinNotReady), the gragas to install; for a project not there to
// load (*project.NotReady), the line that cures it, init or fetch, when one
// does. line is the caller's line maker. The caller keeps its own line for "".
func ProjectNext(err error, again string, line func([]string) (string, error)) string {
	if in, ok := errors.AsType[*project.InNested](err); ok {
		if typed, lerr := line(in.Line); lerr == nil {
			return typed
		}
	}
	if next, ok := copyHint(err); ok {
		return next
	}
	if listsNoRulebook(err) {
		return pinAnew
	}
	if _, ok := errors.AsType[*project.ListRefused](err); ok {
		return project.UpgradeLine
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
	if ref, ok := errors.AsType[*refReleaseNotHeld](err); ok {
		return ref.Advice()
	}
	if nr, ok := errors.AsType[*project.NotReady](err); ok {
		return nr.Next
	}
	return ""
}

// listsNoRulebook is whether err refuses a pin for having no rulebooks member,
// which pinAnew mends and no edit of one line does.
func listsNoRulebook(err error) bool {
	_, ok := errors.AsType[*project.RulebooksMissing](err)
	return ok
}

// planAnew is err as a plan ends on it: not ready, with pinAnew for the
// way out, where err refuses a pin for having no rulebooks member.
func planAnew(err error) error {
	if listsNoRulebook(err) {
		return &apply.NotReadyError{Reason: err.Error(), Hint: pinAnew, Advice: true}
	}
	return err
}

// lockRefused is err, the refusal of the lock at root, or that of the pin beside
// it where the pin has no rulebooks member: the lock's own way out ends in an
// init that refuses such a pin.
func lockRefused(tree port.Tree, root model.Root, err error) error {
	pin, unread := tree.Read(root, projectPinPath)
	if unread != nil {
		return err
	}
	if missing := project.MissingRulebooks(projectPinPath, pin); missing != nil {
		return projectNotReady(missing)
	}
	return err
}

// pinFirst is c with a plan that refuses a pin with no rulebooks member before
// it reads the lock, which would refuse over it first.
func pinFirst(c *Change) *Change {
	plan := c.spec.Plan
	c.spec.Plan = func(ctx context.Context) (model.Plan, error) {
		pin, err := c.p.Tree.Read(c.root, projectPinPath)
		if err == nil {
			err = planAnew(project.MissingRulebooks(projectPinPath, pin))
			if err != nil {
				return model.Plan{}, err
			}
		}
		return plan(ctx)
	}
	return c
}
