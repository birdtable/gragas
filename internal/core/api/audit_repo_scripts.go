package coreapi

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// scripts asks each file of the project's check folders for a caller, where a
// rule binds the key.
func (r *repoRun) scripts(ctx context.Context, a RepoAudit, tracked []audit.Tracked) {
	if !r.rules.Has(audit.KeyScripts) {
		return
	}
	in := audit.ScriptInput{
		Folders: a.CheckFolders, Uncalled: a.Uncalled, Src: a.Src, TaskFiles: a.TaskFiles, Tiers: a.Tiers, Hooks: a.Hooks, Today: a.Today,
		Read: func(name string) (string, error) { return readCapped(a.Src, name) },
	}
	in.NewCI = r.newCI(ctx, a, tracked)
	for _, t := range tracked {
		if !t.Link {
			in.Tracked = append(in.Tracked, t.Path)
		}
	}
	found, unchecked := audit.CheckScripts(r.rules, in)
	r.Findings = append(r.Findings, found...)
	r.unfolded(unchecked)
}

// newCI says the root's .gitlab-ci.yml is a plain tracked file that is new in
// the change, and says it in a line.
func (r *repoRun) newCI(ctx context.Context, a RepoAudit, tracked []audit.Tracked) bool {
	if !slices.ContainsFunc(tracked, func(t audit.Tracked) bool { return t.Path == audit.GitLabCI && !t.Link }) {
		return false
	}
	base, err := a.mergeBase(ctx)
	if errors.Is(err, port.ErrNoBase) || errors.Is(err, port.ErrNoRev) {
		r.part(audit.KeyScripts, "it could not be asked whether "+audit.GitLabCI+" is new: "+err.Error())
		return false
	}
	if err != nil {
		r.cannot(audit.KeyScripts, model.CauseBase, "whether "+audit.GitLabCI+" is new could not be read: "+err.Error())
		return false
	}
	files, err := a.History.Files(ctx, a.Root, base)
	if err != nil {
		r.cannot(audit.KeyScripts, model.CauseHistory, "whether "+audit.GitLabCI+" is new could not be read: "+err.Error())
		return false
	}
	if slices.ContainsFunc(files, func(f model.Entry) bool { return f.Path == audit.GitLabCI && !f.Link }) {
		return false
	}
	r.part(audit.KeyScripts, audit.GitLabCI+" is new in this change: the scripts are judged by the other files")
	return true
}
