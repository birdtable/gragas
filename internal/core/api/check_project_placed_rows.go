package coreapi

// The rows a placedCheck adds to the check, and what they say mends a file.

import (
	"errors"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// unchecked adds a row that names no tool, so it ends no run.
func (c *placedCheck) unchecked(msg string) {
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: msg})
}

// unjudged adds a row the project can end. Where a must rule of tool stands
// behind it, check does not know whether the rule is in force: the row names
// the tool and the rules, ends the run "not ready" and counts them not judged.
func (c *placedCheck) unjudged(tool string, must []model.RuleID, msg string) {
	if len(must) == 0 {
		c.unchecked(msg)
		return
	}
	bindings, _ := c.rulesOf(tool)
	ids := make([]string, len(must))
	for i, id := range must {
		ids[i] = string(id)
		if !slices.Contains(c.out.Unread, id) {
			c.out.Unread = append(c.out.Unread, id)
		}
	}
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Tool: tool, Bindings: bindings, Cause: model.CausePlaced,
		Msg: msg + "; not judged: " + strings.Join(ids, ", ")})
}

// leftOut adds the row of the rules a tool's placed file lacks. Each must rule
// of them is counted as not judged, and where the project can have it written
// there the run is not ready.
func (c *placedCheck) leftOut(l lackingLine) {
	_, all := c.rulesOf(l.tool)
	must := slices.DeleteFunc(slices.Clone(l.rules), func(id model.RuleID) bool { return !slices.Contains(all, id) })
	if l.clash {
		c.clashed(l.tool, l.rules, must, l.msg)
		return
	}
	if l.without != nil && c.waiting != nil {
		c.leftWaiting(l, must)
		return
	}
	if l.ends {
		c.unjudged(l.tool, must, l.msg)
		return
	}
	c.unchecked(l.msg)
	for _, id := range must {
		if !slices.Contains(c.out.Unread, id) {
			c.out.Unread = append(c.out.Unread, id)
		}
	}
}

// clashed adds the row of a key two rules set two ways, in a folder that
// follows both: the project can end it, so it names the tool whether or not a
// must rule is among rules, and counts the rules of the clash.
func (c *placedCheck) clashed(tool string, rules, must []model.RuleID, msg string) {
	if len(must) > 0 {
		ids := make([]string, len(must))
		for i, id := range must {
			ids[i] = string(id)
			if !slices.Contains(c.out.Unread, id) {
				c.out.Unread = append(c.out.Unread, id)
			}
		}
		msg += "; not judged: " + strings.Join(ids, ", ")
	}
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Tool: tool, Bindings: len(rules), Cause: model.CausePlaced, Msg: msg})
}

// counted adds the row of what the project cannot end, so the exit stays: the
// row names each must rule of tool that nothing judged, and the rule is counted
// as not judged.
func (c *placedCheck) counted(tool, msg string) {
	_, all := c.rulesOf(tool)
	must := slices.DeleteFunc(slices.Clone(all), func(id model.RuleID) bool { return c.judgedRule(tool, id) })
	if len(must) == 0 {
		c.unchecked(msg)
		return
	}
	ids := make([]string, len(must))
	for i, id := range must {
		ids[i] = string(id)
		if !slices.Contains(c.out.Unread, id) {
			c.out.Unread = append(c.out.Unread, id)
		}
	}
	c.unchecked(msg + "; not judged: " + strings.Join(ids, ", "))
}

// judgedRule says whether the judgement of the configs found an entry of tool
// for the rule to hold, or not to hold.
func (c *placedCheck) judgedRule(tool string, id model.RuleID) bool {
	return slices.ContainsFunc(c.judgedEntries, func(j audit.Judged) bool {
		return j.Tool == tool && j.Rule == string(id) && (j.Why == "" || knownNotHeld(j.Why))
	})
}

// notHeldToRelease adds the rows of placed files that were held to no release,
// for each tool the lock or the project keeps a placed file of. Where err says
// the cache does not hold the release, fetching it ends that. With any other
// cause a file the lock holds ends the run all the same (notHeldRow).
func (c *placedCheck) notHeldToRelease(err error, kept []string, msg string) {
	held := slices.Clone(kept)
	if record := c.l.Records.Lock; record.ReleaseVersion() != "" {
		for _, f := range record.Tools {
			held = append(held, f.Path)
		}
	}
	var tools []string
	for _, at := range held {
		if tool := project.PlacedTool(at); tool != "" && !slices.Contains(tools, tool) {
			if _, must := c.rulesOf(tool); len(must) > 0 {
				tools = append(tools, tool)
			}
		}
	}
	// fetching ends a release the cache does not hold, and that end is kept
	fetch := errors.Is(err, port.ErrNotFetched)
	locked := map[string][]string{}
	if !fetch {
		locked = c.lockedPlaced(func(string) bool { return false })
		tools = slices.AppendSeq(tools, maps.Keys(locked))
	}
	slices.Sort(tools)
	rows := len(c.out.NotChecked)
	for _, tool := range slices.Compact(tools) {
		switch {
		case fetch:
			c.unjudgedTool(tool, msg+"; type "+project.FetchLine+" to get the release the lock holds")
		case len(locked[tool]) > 0 && !c.ends(tool):
			c.notHeldRow(tool, locked[tool], msg)
		default:
			c.counted(tool, msg)
		}
	}
	if len(c.out.NotChecked) == rows {
		c.unchecked(msg)
	}
}

// unjudgedTool is unjudged over every must rule of tool.
func (c *placedCheck) unjudgedTool(tool, msg string) {
	_, must := c.rulesOf(tool)
	c.unjudged(tool, must, msg)
}

// failed adds the row of a tool whose build failed. Nothing of the project's
// own was compared, so the row names the tool: with a rule that applies here
// check ends not ready, and each must rule of it counts as not judged.
func (c *placedCheck) failed(tool, msg string) {
	bindings, must := c.rulesOf(tool)
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Tool: tool, Bindings: bindings, Msg: msg})
	c.mustUnread(must)
}

// saidOf says whether a row of tool already says cause, as the row of a plugin
// that did not open does: a second row would count the tool twice. Each must
// rule of tool still counts as not judged, and way, the line the second row
// would have said to type, goes on the row that stays where it lacks it.
func (c *placedCheck) saidOf(tool, cause, way string) bool {
	i := slices.IndexFunc(c.out.NotChecked, func(n model.NotChecked) bool {
		return n.Tool == tool && n.Bindings > 0 && strings.Contains(n.Msg, cause)
	})
	if i < 0 {
		return false
	}
	if row := &c.out.NotChecked[i]; way != "" && !strings.Contains(row.Msg, way) {
		row.Msg = withLine(row.Msg, way, c.say)
	}
	_, must := c.rulesOf(tool)
	c.mustUnread(must)
	return true
}

// mustUnread counts each rule of must as not judged.
func (c *placedCheck) mustUnread(must []model.RuleID) {
	for _, id := range must {
		if !slices.Contains(c.out.Unread, id) {
			c.out.Unread = append(c.out.Unread, id)
		}
	}
}

// failedBy is failed for err, which the row says as said after lead, with the
// plugin cause where the plugin was not run. Where the packages the tool loads are not installed, the row says what
// the audit's says of them (auditRows): no row of the audit may stand beside
// it, as for a tool whose plugin names no config. of is the config the row is
// of, nil for the tool as a whole.
func (c *placedCheck) failedBy(tool, lead, said string, err error, of *model.ConfigAt) {
	c.failed(tool, toolSaid(c.in.book, tool, lead, said))
	row := &c.out.NotChecked[len(c.out.NotChecked)-1]
	if unrun, refused := audit.NotRun(err); unrun {
		row.Cause, row.Refused = model.CausePlugin, refused
	}
	if errors.Is(err, port.ErrNoPackages) {
		_, must := c.rulesOf(tool)
		row.Cause, row.Msg = model.CauseBuild, installThem(row.Msg, must, of)
	}
}

// rowsFolder is the config at dir, one of the n folders with a config of the
// tool, as a row says it: with the rules of the packages it governs. It is nil
// for the only folder, whose row is of the tool as a whole.
func rowsFolder(dir string, n int, governed []plugin.BuildPackage) *model.ConfigAt {
	if n == 1 {
		return nil
	}
	out := &model.ConfigAt{Dir: dir}
	for _, p := range governed {
		for _, e := range p.Entries {
			for _, id := range e.Rules {
				out.Rules = append(out.Rules, model.RuleID(id))
			}
		}
	}
	return out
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

// unshown adds the row of a tool that is served in a project in a folder and
// whose paths nobody has shown right there.
func (c *placedCheck) unshown(tool string) {
	if belowRoot(c.l.Folder) && !slices.Contains(c.ask.Readers.Shown, tool) {
		c.counted(tool, tool+": in a project in a folder of its repository nobody has shown yet that every path of this tool is counted right")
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
