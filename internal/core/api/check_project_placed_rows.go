package coreapi

// The rows a placedCheck adds to the check, and what they say mends a file.

import (
	"errors"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// unchecked adds a row that names no tool, so it ends no run.
func (c *placedCheck) unchecked(msg string) {
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: msg})
}

// failed adds the row of a tool whose build failed. Nothing of the project's
// own was compared, so the row names the tool: with a rule that applies here
// check ends not ready, and each must rule of it counts as not judged.
func (c *placedCheck) failed(tool, msg string) {
	bindings, must := c.rulesOf(tool)
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Tool: tool, Bindings: bindings, Msg: msg})
	for _, id := range must {
		if !slices.Contains(c.out.Unread, id) {
			c.out.Unread = append(c.out.Unread, id)
		}
	}
}

// failedBy is failed for err, with the plugin cause where the plugin was not
// run.
func (c *placedCheck) failedBy(tool, msg string, err error) {
	c.failed(tool, msg)
	if unrun, refused := audit.NotRun(err); unrun {
		row := &c.out.NotChecked[len(c.out.NotChecked)-1]
		row.Cause, row.Refused = model.CausePlugin, refused
	}
}

// differs adds the finding of a placed file, or of the settings that are merged
// into it, at the path at from the root.
func (c *placedCheck) differs(at, msg, fix string) {
	c.out.Findings = append(c.out.Findings, gateFinding(model.GateInstalledFileDiffers, "file "+at, at, 0, msg, fix))
}

// outOfDate adds the finding of the placed file at at, which no person changed
// and which placing again mends.
func (c *placedCheck) outOfDate(at, msg, remedy string) {
	c.out.Findings = append(c.out.Findings, gateFinding(model.GatePlacedOutOfDate, "file "+at, at, 0, msg, remedy))
}

// notServed adds the finding of a tool that err says isn't served where the
// project lies, and says whether it did.
func (c *placedCheck) notServed(tool string, err error) bool {
	u, ok := errors.AsType[*unserved](err)
	if ok {
		at := path.Join(c.l.Folder, ".gragas", presetsDir, tool)
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateWiringMissing, "the config of "+tool, at, 0, u.why.Reason, u.why.Hint))
	}
	return ok
}

// unshown adds the row of a tool that is served in a project in a folder since
// its build asks for no line, and whose paths nobody has shown right there.
func (c *placedCheck) unshown(tool string) {
	if belowRoot(c.l.Folder) {
		c.unchecked(tool + ": in a project in a folder of its repository nobody has shown yet that every path of this tool is counted right")
	}
}

// unread adds a row for each file of kept that why gives a reason for.
func (c *placedCheck) unread(kept []string, why func(at string) string) {
	for _, at := range kept {
		if says := why(at); says != "" {
			c.unchecked("gragas reads nothing of " + plugin.Shown(path.Join(c.l.Folder, at)) + ": " + says)
		}
	}
}

// What mends a placed file: one that is gone or is as gragas placed it is
// written again, and one that holds a person's lines is moved away first,
// since no command overwrites it.
const (
	placeAgain  = "type " + presetLine + " to place it again"
	takeAway    = "type " + presetLine + " to take it away"
	takeRelease = "move it away, then type " + presetLine + " to place the release's; lines of your own go in the file its tool's plugin builds in"
)
