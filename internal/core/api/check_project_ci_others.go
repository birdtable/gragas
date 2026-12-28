package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A tool of other parts than the project's is asked for the copy its line runs
// only where a CI file starts the line (check_project_not_held.go).

// ofOthers adds to out, for each tool of other parts than every unit's that has
// no opened plugin with such a line, that the copy its line runs was not held, where a CI file
// starts the line, or names its file in steps that could not be judged. The line
// is the one the release ships, so a plugin that is not installed hides none;
// tabled looks for that of an opened one. A shipped manifest that cannot be read
// is asked for too, since its line is not known. What CI could not be asked is a
// row.
func (c ciTools) ofOthers(in wiredProject, places []string, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	var started []string
	for _, tool := range slices.Sorted(maps.Keys(c.others)) {
		if m, opened := c.manifests[tool]; !c.others[tool] || opened && takesTable(m) {
			continue
		}
		manifests, refused := c.shipped(tool)
		starts := len(refused) > 0
		var whys []string
		for _, m := range manifests {
			if !takesTable(m) {
				continue
			}
			begun, open := c.startsLine(in, places, tool, m, mask)
			starts, whys = starts || begun, append(whys, open...)
		}
		if starts {
			started = append(started, tool)
		}
		slices.Sort(whys)
		out.NotChecked = append(out.NotChecked, tabledTool{name: tool, mask: mask}.notJudged(slices.Compact(whys))...)
	}
	if len(started) > 0 {
		out.Findings = append(out.Findings, c.notHeldRuns(started)...)
	}
	return out
}

// startsLine says whether a CI file starts the run line of m, the manifest of
// tool, or names its file where the steps could not be judged. open is why a
// place was not looked at.
func (c ciTools) startsLine(in wiredProject, places []string, tool string, m plugin.Tool, mask func(string) string) (starts bool, open []string) {
	command, unfilled := commandInCI(tool, m, c.words, mask)
	if command == "" {
		if anyCI(in, places) {
			open = []string{firstSaid(unfilled, "its plugin gives no command that reads the whole tree")}
		}
		return false, open
	}
	seen := seePlaces(in, places, c.lineOf(in, m, command))
	return seen.starts || len(seen.unsafe) > 0, slices.Concat(seen.open, seen.unread)
}
