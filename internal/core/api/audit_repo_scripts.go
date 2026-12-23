package coreapi

import (
	"github.com/birdtable/gragas/internal/core/audit"
)

// scripts asks each file of the project's check folders for a caller, where a
// rule binds the key.
func (r *repoRun) scripts(a RepoAudit, tracked []audit.Tracked) {
	if !r.rules.Has(audit.KeyScripts) {
		return
	}
	in := audit.ScriptInput{
		Folders: a.CheckFolders, Uncalled: a.Uncalled, Src: a.Src, TaskFiles: a.TaskFiles, Tiers: a.Tiers, Hooks: a.Hooks, Today: a.Today,
		Read: func(name string) (string, error) { return readCapped(a.Src, name) },
	}
	for _, t := range tracked {
		if !t.Link {
			in.Tracked = append(in.Tracked, t.Path)
		}
	}
	found, unchecked := audit.CheckScripts(r.rules, in)
	r.Findings = append(r.Findings, found...)
	r.unfolded(unchecked)
}
