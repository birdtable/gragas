package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// unusedProjectFiles adds a finding for each file of a project's own settings
// that an installed plugin merges, since no run of this version places the
// merged file. A later version that places it replaces this with the real check.
func unusedProjectFiles(ctx context.Context, repo fs.FS, l project.Loaded, plugins AuditPlugins, tested *model.Tested, out model.ProjectCheck) model.ProjectCheck {
	if plugins.Root == "" {
		return out
	}
	// no plugin is opened for a project that keeps no presets folder
	dir := path.Join(l.Folder, ".gragas", presetsDir)
	if _, err := fs.Stat(repo, dir); errors.Is(err, fs.ErrNotExist) {
		return out
	}
	unchecked := func(why string) {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the project's own settings files below " + dir + " were not checked: " + why})
	}
	chosen, err := chosenPlugins(ctx, plugins.Plugins, plugins.Root, tested)
	if err != nil {
		unchecked(err.Error())
		return out
	}
	for _, tool := range canon.SortedKeys(chosen) {
		merge := chosen[tool].Manifest().Merge
		if merge == nil {
			continue
		}
		name := path.Join(dir, tool, merge.Project)
		switch _, err := fs.Stat(repo, name); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			unchecked(err.Error())
		default:
			out.Findings = append(out.Findings, gateFinding(model.GateToolConfig, "tool "+tool, name, 0,
				name+" is not used by this version of gragas: "+tool+" runs without the settings in it",
				"remove "+name+", or move its settings to where "+tool+" reads them today"))
		}
	}
	if err := closePresetPlugins(chosen); err != nil {
		unchecked(err.Error())
	}
	return out
}
