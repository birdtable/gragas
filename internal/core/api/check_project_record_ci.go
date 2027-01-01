package coreapi

// The record of old findings names the tools it counts. Each has its report
// held to the record in CI, by gragas baseline --check after the linter: gragas
// check counts no findings.

import (
	"errors"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// countsRun says of each tool whose old findings the record holds that no CI
// step runs gragas baseline --check for it. Where a call gragas does not read
// may run it, that is said as not judged.
func (c *placedCheck) countsRun(file string, tools []string) {
	if c.counts.rule == "" || len(tools) == 0 {
		return
	}
	for _, tool := range tools {
		got := c.baselineRun(tool)
		switch {
		case got.Runs:
		case got.Unread != "":
			msg := "whether CI runs gragas baseline --check for " + c.say(tool) + " was not checked: " + c.say(got.Unread)
			c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: audit.Unjudged(audit.KeyBaselines, msg).String(), Counted: c.counts.must})
		default:
			msg := file + " holds the old findings of " + c.say(tool) + ", and no CI step runs gragas baseline --check for it so that its failing counts"
			line := "gragas baseline <its report> --tool " + c.say(tool) + " --check"
			fix := "after the step that runs " + c.say(tool) + ", add the step: " + line
			if got.Why != "" {
				msg += ": " + c.say(got.Why)
				fix = "run the line in a step with no condition, on a line of its own: " + line
			}
			c.exitFinding(file, "the CI step of the record of "+c.say(tool), msg, fix)
		}
	}
}

// baselineRun reads the CI files for the line of tool.
func (c *placedCheck) baselineRun(tool string) (out project.BaselineCI) {
	places := c.ask.Tiers.table.Wired[string(model.WiringCI)]
	if len(places) == 0 {
		return project.BaselineCI{Unread: "this gragas holds no tier table that names the CI files"}
	}
	repo, err := c.tree.FS(c.l.Root)
	if err != nil {
		return project.BaselineCI{Unread: "the CI files cannot be read: " + err.Error()}
	}
	files, unlisted := wiredFiles(repo, c.l.Folder, places)
	if len(unlisted) > 0 {
		out.Unread = unlisted[0]
	}
	read := func(name string) ([]byte, error) {
		text, err := readCapped(repo, name)
		return []byte(text), err
	}
	for _, f := range files {
		data, err := read(f)
		switch {
		case errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(repo, f):
			continue
		case err != nil:
			out.Unread = firstSaid(out.Unread, f+": "+err.Error())
		case !isWorkflow(f):
			out.Unread = firstSaid(out.Unread, f+" is no GitHub workflow, the one kind of CI file gragas reads for the line")
		default:
			got := c.ask.Readers.Words.read.ReadCIBaseline(read, c.l.Folder, f, data, tool)
			if got.Runs {
				return got
			}
			out.Unread, out.Why = firstSaid(out.Unread, got.Unread), firstSaid(out.Why, got.Why)
		}
	}
	return out
}
