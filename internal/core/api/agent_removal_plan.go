package coreapi

// The plan that takes agents out.

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// removalPlan is the plan of an opt-out as a person reads it, and the lines its
// closing words say again: each file left, and each removed that no plugin was
// here to confirm, since a run given --apply at once prints no plan. The rows of
// stay are left in the lock.
func removalPlan(names, stay []string, listed []model.WrittenFile, removal model.AgentPlan, at map[string]plugin.HarnessSpec, left []string) (model.Plan, []string) {
	var pl model.Plan
	var lines []string
	of := map[string]string{}
	for _, w := range listed {
		of[w.Path] = w.Plugin
	}
	var unconfirmed []string
	for _, t := range removal.Targets {
		line := "remove " + t.Path
		if _, here := at[of[t.Path]]; !here {
			line += ", which the plugin " + of[t.Path] + " is not here to confirm"
			unconfirmed = append(unconfirmed, "removed "+t.Path+", which the plugin "+of[t.Path]+" was not here to confirm")
		}
		lines = append(lines, line)
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + t.Path, Field: "content", Before: "written by gragas"})
	}
	for _, name := range names {
		pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "plugin:" + name, Field: "lock", Before: "opted in"})
		if slices.Contains(stay, name) {
			lines = append(lines, "turn "+name+" off: the release ships it, so its row stays in "+projectLockPath)
			continue
		}
		lines = append(lines, "take "+name+" out of "+projectLockPath)
	}
	kept := left
	for _, p := range removal.Left {
		why := " is in the lock's list and is no file the plugin " + of[p] + " writes"
		if _, here := at[of[p]]; !here {
			why = " is in the lock's list, and the plugin " + of[p] + " is not here to confirm it as its own"
		}
		kept = append(kept, p+why+": it is left as it is")
	}
	for _, p := range removal.Edited {
		kept = append(kept, p+", edited since gragas wrote it: it is left as it is")
	}
	if len(kept) > 0 {
		kept = append(kept, "a file left: it is no longer in gragas's list and is yours to keep or delete")
	}
	pl.Sections = []model.Section{{Title: "what changes", Lines: append(lines, kept...)}}
	return pl, append(unconfirmed, kept...)
}
