package coreapi

// The record of weaker lines and comments against the one at the merge base:
// it gains no line and loses no tool it names.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// recordAtBase is what the record at the merge base holds that upgrade must
// not write again: the tools it names, or all where the file was taken away.
type recordAtBase struct {
	tools []string
	lost  bool
}

// recordSinceBase holds the record to the one at the merge base, tool by tool,
// and adds a finding for each line a tool named there has gained, for each such
// tool the record no longer names, and for a record that is gone. A tool the
// base's record does not name may be written whole.
func (c *placedCheck) recordSinceBase(ctx context.Context, file string, now project.WeakerRecord, here bool) recordAtBase {
	unheld := func(why string) {
		c.unchecked("whether " + file + " gained a line or lost a tool since the merge base was not checked: " + c.say(why))
	}
	data, why, based, linked := fileAtBase(ctx, c.l, file, c.ask)
	switch {
	case !here && !based:
		// nothing says there ever was one
		return recordAtBase{}
	case !here && why == "":
		c.recordGone(file, file+" is at the merge base and not here: the record of weaker lines was taken away", "file "+file)
		return recordAtBase{lost: true}
	case linked != "":
		unheld(linked + " is a symbolic link at the merge base")
		return recordAtBase{}
	case why != "":
		unheld(why)
		return recordAtBase{lost: !here}
	case data == nil:
		return recordAtBase{}
	}
	base, err := project.ParseWeakerRecord(file+" at the merge base", data)
	if err != nil {
		unheld(err.Error())
		return recordAtBase{}
	}
	for _, tool := range base.Tools {
		if !slices.Contains(now.Tools, tool) {
			c.recordGone(file, file+" no longer names "+c.say(tool)+", as it does at the merge base", "record "+c.say(tool))
		}
	}
	for _, tool := range base.CommentTools {
		if !slices.Contains(now.CommentTools, tool) {
			c.recordGone(file, file+" no longer says the comments of "+c.say(tool)+" are written, as it does at the merge base", "record "+c.say(tool))
		}
	}
	c.gained(file, base.CommentTools, base.Comments, now.Comments, "a comment that switches %s off in %s")
	c.gained(file, base.Tools, base.Lines, now.Lines, "a weaker line of %s in %s")
	return recordAtBase{tools: base.Tools}
}

// recordGone adds the finding of a record, or of a tool's part in it, that was
// taken away, whose way out is to put it back.
func (c *placedCheck) recordGone(file, msg, name string) {
	f := gateFinding(model.GateToolConfig, name, file, 0, msg, "put "+file+" back as git has it")
	f.New = true
	c.out.Findings = append(c.out.Findings, f)
}

// gained adds a finding for each line of now that the merge base's record had
// not, of a tool it marks, whose lines are was. said takes the rule and file.
func (c *placedCheck) gained(file string, marked []string, was, now []project.WeakerLine, said string) {
	added, _ := project.MatchWeaker(was, now)
	for _, i := range added {
		l := now[i]
		if !slices.Contains(marked, l.Tool) {
			continue
		}
		f := gateFinding(model.GateToolConfig, "record "+c.say(l.Rule), file, 0,
			file+" has "+fmt.Sprintf(said, c.say(l.Rule), c.say(l.File))+" that it had not at the merge base",
			"take the line out of "+file+": the record only shrinks")
		// a line of a part not followed cites no rule and still fails: once on
		// the merge base it would count as recorded when the part is followed
		if part, _, _ := strings.Cut(l.Rule, "."); slices.Contains(c.l.Pin.Parts(), part) {
			f = ruleFinding(l.Rule, f)
		}
		f.New = true
		c.out.Findings = append(c.out.Findings, f)
	}
}
