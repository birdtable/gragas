package coreapi

// The files the lock holds below .gragas/presets that a run could not hold to
// the release. Nobody looked at them, so none is said to be wrong, and the run
// does not end green over them: a row of their tool ends it "not ready".

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// lockedPlaced is the files the lock holds below .gragas/presets, as paths of
// the root, by the tool each is of, less those skip says are seen to.
func (c *placedCheck) lockedPlaced(skip func(at string) bool) map[string][]string {
	out := map[string][]string{}
	if c.l.Records.Lock.ReleaseVersion() == "" {
		return out
	}
	for _, h := range c.l.Records.Lock.Tools {
		tool := project.PlacedTool(h.Path)
		if at := path.Join(c.l.Folder, h.Path); tool != "" && !skip(at) {
			out[tool] = append(out[tool], at)
		}
	}
	return out
}

// foundFor remembers that the build of tool ended in a finding, which fails the
// run: its locked files need no row that ends it "not ready".
func (c *placedCheck) foundFor(tool string) {
	if c.found == nil {
		c.found = map[string]bool{}
	}
	c.found[tool] = true
}

// keepToolless remembers the row just added where it names no tool, as the one
// that says why tool's files were not held.
func (c *placedCheck) keepToolless(tool string) {
	if i := len(c.out.NotChecked) - 1; c.out.NotChecked[i].Tool == "" {
		if c.toolless == nil {
			c.toolless = map[string]int{}
		}
		c.toolless[tool] = i
	}
}

// neverSeen ends the run for the lock's placed files that dropped could not hold:
// those of a tool whose build had no answer, and where all is false, every one
// no build of this run lists.
func (c *placedCheck) neverSeen(all bool) {
	built := map[string]bool{}
	for _, files := range c.built {
		for _, f := range files {
			built[path.Join(c.l.Folder, f.Path())] = true
		}
	}
	left := c.lockedPlaced(func(at string) bool { return built[at] || c.named(at) })
	for _, tool := range slices.Sorted(maps.Keys(left)) {
		_, answered := c.built[tool]
		if c.found[tool] || all && (answered || !slices.Contains(c.from.tools(), tool)) || c.ends(tool) {
			continue
		}
		c.endFor(tool, left[tool])
	}
}

// ends says whether a row of tool ends the run already.
func (c *placedCheck) ends(tool string) bool {
	return slices.ContainsFunc(c.out.Unjudged(), func(n model.NotChecked) bool { return n.Tool == tool })
}

// endFor makes the row that says why tool's files were not held end the run,
// and adds one where no row says it.
func (c *placedCheck) endFor(tool string, files []string) {
	i := slices.IndexFunc(c.out.NotChecked, func(n model.NotChecked) bool { return n.Tool == tool })
	if at, ok := c.toolless[tool]; i < 0 && ok {
		i = at
	}
	if i < 0 {
		bindings, _ := c.rulesOf(tool)
		c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Tool: tool, Bindings: bindings, Contract: true, Cause: model.CauseTool,
			Msg: "no build of " + tool + " listed what it places, and " + notHeldSaid(files) +
				", so mend what check says of " + tool + " and run gragas check again"})
		return
	}
	row := &c.out.NotChecked[i]
	// the files go first: the row ends with its cause and the line to type
	row.Tool, row.Contract, row.Msg = tool, true, notHeldSaid(files)+": "+row.Msg
	row.Bindings, _ = c.rulesOf(tool)
}

// notHeldSaid names the file, or the first of them with the count of the rest.
func notHeldSaid(files []string) string {
	if len(files) == 1 {
		return "the placed file " + files[0] + " the lock holds was not held to the release"
	}
	return fmt.Sprintf("the placed files %s and %d more the lock holds were not held to the release", files[0], len(files)-1)
}

// notHeldRow is the row of a tool whose locked files no release was read for,
// msg the cause. It ends the run by itself, and names and counts each must rule
// of the tool that nothing judged.
func (c *placedCheck) notHeldRow(tool string, files []string, msg string) {
	bindings, all := c.rulesOf(tool)
	row := model.NotChecked{Tool: tool, Bindings: bindings, Contract: true, Cause: model.CausePlaced,
		Msg: msg + "; " + notHeldSaid(files) + ", so mend what this row says and run gragas check again"}
	must := slices.DeleteFunc(slices.Clone(all), func(id model.RuleID) bool { return c.judgedRule(tool, id) })
	if len(must) > 0 {
		ids := make([]string, len(must))
		for i, id := range must {
			ids[i] = string(id)
		}
		c.mustUnread(must)
		row.Msg += "; not judged: " + strings.Join(ids, ", ")
	}
	c.out.NotChecked = append(c.out.NotChecked, row)
}
