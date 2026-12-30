package coreapi

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// unnamed adds the row of a placed file of tool that nothing names. there says
// that a file which could name it is in the project. Where none is, and none
// was at the merge base, the project is at its first check: the must rules are
// counted as not judged and the row ends nothing (S40). In a CI's run, where a
// folder of places is reached through a link, which check does not follow, and
// where the merge base can't say it, the row ends the run "not ready". Where
// that is for want of a base ref, the row says how to name one, as init does.
func (c *placedCheck) unnamed(ctx context.Context, repo fs.FS, tool string, places []string, there bool, msg string) {
	switch {
	case there || c.ask.CI || linkedPlace(repo, c.l.Folder, places):
		c.unjudgedTool(tool, msg)
	case !c.noneAtBase(ctx, places):
		c.unjudgedTool(tool, msg+c.baseStepSaid(ctx))
	default:
		c.counted(tool, msg)
	}
}

// linkedPlace says whether a folder that places name, under the repository's
// root or under folder, is a link or is reached through one.
func linkedPlace(repo fs.FS, folder string, places []string) bool {
	return slices.ContainsFunc(bothRoots(folder, places), func(place string) bool { return linked(repo, path.Dir(place)) })
}

// bothRoots are places under the repository's root and under folder.
func bothRoots(folder string, places []string) []string {
	var out []string
	for _, place := range places {
		out = append(out, path.Join(".", place), path.Join(folder, place))
	}
	return out
}

// noneAtBase says that the merge base was read and held no file of places, and
// nothing that is no folder, a link say, where a folder of places would be.
// With no merge base, or one that can't be read, it says no.
func (c *placedCheck) noneAtBase(ctx context.Context, places []string) bool {
	h, base, why := mergeBase(ctx, c.l, c.ask)
	if why != "" {
		return false
	}
	entries, err := h.Files(ctx, c.l.Root, base)
	if err != nil {
		return false
	}
	at := bothRoots(c.l.Folder, places)
	for _, e := range entries {
		if ok, err := placed(c.l.Folder, places, e.Path); ok || err != nil {
			return false
		}
		if slices.ContainsFunc(at, func(place string) bool { return strings.HasPrefix(place, e.Path+"/") }) {
			return false
		}
	}
	return true
}

// withConfigs are places and the names tool looks for its config under.
func (c *placedCheck) withConfigs(places []string, tool string) []string {
	return append(slices.Clone(places), c.configNames(tool)...)
}
