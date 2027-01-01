package coreapi

// The record of weaker lines, comments and old findings against the one at the
// merge base: it gains no line, raises no count and loses no tool it names.

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/core/audit"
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
// and adds a finding for each line or count a tool named there has gained, for
// each such tool the record no longer names, and for a record that is gone. A
// tool the base's record does not name may be written whole.
func (c *placedCheck) recordSinceBase(ctx context.Context, file string, now project.WeakerRecord, here bool) recordAtBase {
	unheld := func(why string) {
		msg := "whether " + file + " gained a line, raised a count or lost a tool since the merge base was not checked: " + c.say(why)
		// a record with counts of old findings, or one that is gone, may have
		// one that grew
		if c.counts.rule == "" || here && len(now.FindingTools) == 0 {
			c.unchecked(msg)
			return
		}
		c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: audit.Unjudged(audit.KeyBaselines, msg).String(), Counted: c.counts.must})
	}
	data, why, based, linked := fileAtBase(ctx, c.l, file, c.ask)
	switch {
	case !here && !based:
		// nothing says there ever was one
		return recordAtBase{}
	case !here && why == "":
		c.recordGone(file, file+" is at the merge base and not here: the record was taken away", "file "+file)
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
	current, brought := c.recordIDs(ctx)
	base = base.Renamed(current)
	// a rule a pair brings records to was counted there, at none
	for _, tool := range base.FindingTools {
		for _, id := range brought {
			base.Findings = append(base.Findings, model.BaselineRow{Tool: tool, Rule: id})
		}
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
	for _, tool := range base.FindingTools {
		if !slices.Contains(now.FindingTools, tool) {
			c.recordGone(file, file+" no longer says the old findings of "+c.say(tool)+" are recorded, as it does at the merge base", "record "+c.say(tool))
		}
		c.raised(file, tool, base.Findings, now.Findings)
	}
	c.putOff(file, base, now)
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
		of := c.say(l.Rule)
		if l.Rule == "" {
			of = "no rule, of " + c.say(l.Tool) + ","
		}
		in := " for the project's own folder"
		switch {
		case l.Theirs == "":
			// a comment holds in no folder
			in = ""
		case l.Everywhere:
			in = " everywhere"
		case l.Folder != "":
			in = " for the folder " + c.say(l.Folder)
		}
		f := gateFinding(model.GateToolConfig, "record "+of, file, 0,
			file+" has "+fmt.Sprintf(said, of, c.say(l.File))+in+" that it had not at the merge base",
			"take the line out of "+file+": the record only shrinks")
		// a line of a part not followed cites no rule and still fails: once on
		// the merge base it would count as recorded when the part is followed
		if followedID(c.l.Pin, l.Rule) {
			f = ruleFinding(l.Rule, f)
		}
		f.New = true
		c.out.Findings = append(c.out.Findings, f)
	}
}

// raised adds a finding for each count of tool in now that the merge base's
// record, which holds was, would not let in: by the rule of gragas baseline,
// with a rule counted for the first time and a moved file let in.
func (c *placedCheck) raised(file, tool string, was, now []model.BaselineRow) {
	mine := slices.DeleteFunc(slices.Clone(now), func(r model.BaselineRow) bool { return r.Tool != tool })
	for _, g := range project.CountReport(was, mine, tool, project.Recording{NewRules: true, Moved: true}).Grown {
		before := "none"
		if g.Was > 0 {
			before = strconv.Itoa(g.Was)
		}
		f := gateFinding(model.GateToolConfig, "record "+c.say(g.Rule), file, 0,
			file+" counts "+strconv.Itoa(g.Now)+" of "+c.say(g.Rule)+" in "+c.say(g.Path)+", where the merge base counted "+before,
			"put the count back in "+file+": a count only goes down")
		// a finding of a rule on trial is only listed, and a grown count fails
		// with no rule at all: such a rule is not put on it
		if !c.counts.trial {
			f = ruleFinding(c.counts.rule, f)
		}
		f.New = true
		c.out.Findings = append(c.out.Findings, f)
	}
}
