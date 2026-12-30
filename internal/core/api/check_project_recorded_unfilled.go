package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// unfilled says why no run was held to a row: a file the row names, or one its judge needs, can't be read as what it
// is, or git gave no answer. For a rule on trial it is a line.
func (c *recordedCheck) unfilled(r recordedRule, h model.HeldCheck, err error) {
	const mend = "mend the file, commit it, and make the run again"
	if at, ok := errors.AsType[*notCited](err); ok {
		c.refuseHeld(r.id, !r.trial, c.word(at.path)+", which its row in "+c.word(c.file)+" names, "+at.why, recordedRow)
		return
	}
	if at, ok := errors.AsType[*notReadFile](err); ok {
		why := c.text(at.why)
		if at.path != "" {
			why = c.word(at.path) + " " + why
		}
		fix := mend
		if at.fix != "" {
			fix = at.fix
		}
		c.refuseHeld(r.id, !r.trial, "no run was held to it: "+why, fix)
		return
	}
	if _, ok := errors.AsType[*proof.RecordRefusal](err); ok {
		c.refuseHeld(r.id, !r.trial, "a list its row names was not read: "+c.whyOf(err), mend)
		return
	}
	c.notChecked(r, h, "", []string{"git gave no answer: " + c.text(err.Error())}, nil)
}
