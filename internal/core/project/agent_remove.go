package project

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// PlanAgentRemoval is what takes the harnesses names out of a project: their
// entries leave the list, and each file of written that is theirs, has in held
// (the digest of each plain file there is) the listed bytes and is one of the
// harness's own is removed. An edited one is named and left, and so is one
// that is not the harness's own. at holds what each harness whose plugin is at
// hand says, which decides alone; for another the list has to read as one
// harness's, else none of its files is removed.
func PlanAgentRemoval(written []model.WrittenFile, names []string, held map[string]model.Digest, at map[string]plugin.HarnessSpec) model.AgentPlan {
	var out model.AgentPlan
	one := map[string]bool{}
	for _, name := range names {
		one[name] = ofOneHarness(written, name)
	}
	for _, w := range written {
		if !slices.Contains(names, w.Plugin) {
			out.Written = append(out.Written, w)
			continue
		}
		on, there := held[w.Path]
		if !there {
			continue
		}
		spec, here := at[w.Plugin]
		own := one[w.Plugin] && harnessPath(w.Path)
		if here {
			own = gives(spec, w.Path)
		}
		switch {
		case !here && !one[w.Plugin]:
			out.Left = append(out.Left, w.Path)
		case on != w.Digest:
			out.Edited = append(out.Edited, w.Path)
		case !own:
			out.Left = append(out.Left, w.Path)
		default:
			out.Targets = append(out.Targets, model.Target{Path: w.Path, Before: on, Delete: true})
		}
	}
	return out
}

// ofOneHarness is whether the entries of the plugin name could be what one
// harness wrote: all right in one folder below the project, and at most one,
// the index, by a name that is no rule file's.
func ofOneHarness(written []model.WrittenFile, name string) bool {
	folder, odd := "", 0
	for _, w := range written {
		if w.Plugin != name {
			continue
		}
		dir := path.Dir(w.Path)
		if dir == "." || folder != "" && dir != folder {
			return false
		}
		folder = dir
		if !ruleName(path.Base(w.Path)) {
			odd++
		}
	}
	return odd <= 1
}

// Markdown is whether p ends as the files of a harness do.
func Markdown(p string) bool {
	end := path.Ext(p)
	return end == ".md" || end == ".mdc"
}

// harnessPath is whether p may be a file of a harness: it ends as one does and
// no step of it is a device's name.
func harnessPath(p string) bool {
	return Markdown(p) && !slices.ContainsFunc(strings.Split(p, "/"), model.DeviceName)
}

// gives is whether p is a file gragas would write for the harness.
func gives(harness plugin.HarnessSpec, p string) bool {
	return harnessPath(p) && freshName(harness, p) == nil
}
