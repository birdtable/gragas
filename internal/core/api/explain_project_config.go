package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// configOf is the config files of tool in the unit at dir, "" for the pin's
// folder: the nearest of the names its reader gives from there up to the root,
// as check finds it, none when the project has none. A tool with no
// such row is found by its plugin's manifest, as check finds it, and one that
// is not there or cannot be told is an error: it is never read as the tool's
// defaults.
func (r *projectRead) configOf(ctx context.Context, tool, dir string) ([]project.ConfigFile, error) {
	for _, rd := range r.ask.Readers.Rows {
		// Its plugin is asked with no file.
		if rd.Tool == tool && rd.Kind == audit.KindNoConfig {
			return nil, nil
		}
		if rd.Tool == tool && len(rd.Files) > 0 && rd.Kind != kindCountOnly {
			files, err := project.ConfigSet(r.p.Tree, r.l, []project.ToolFiles{{Tool: tool, Files: rd.Files}}, dir)
			if err != nil {
				return nil, fmt.Errorf("find the config of %s: %w", tool, err)
			}
			return files, nil
		}
	}
	return r.pluginConfigOf(ctx, tool, dir)
}

// pluginConfigOf is configOf for a tool its plugin's manifest names the config
// of; none for a tool with no plugin, which reading its entries says.
func (r *projectRead) pluginConfigOf(ctx context.Context, tool, dir string) ([]project.ConfigFile, error) {
	m, found, err := r.manifestOf(ctx, tool)
	if err != nil || !found {
		return nil, err
	}
	if dir == "" {
		dir = r.l.Folder
	}
	return manifestConfig(toolReader{tree: r.p.Tree, l: r.l, manifest: m}, dir)
}

// keepsRuleFiles is whether the plugin of tool says it keeps each rule in a
// file of its own.
func (r *projectRead) keepsRuleFiles(ctx context.Context, tool string) (bool, error) {
	m, found, err := r.manifestOf(ctx, tool)
	if err != nil || !found {
		return false, err
	}
	return m.Config != nil && m.Config.RuleFiles != nil, nil
}

// manifestOf is the manifest of tool's plugin, found false where the project
// has none or the run holds no plugin root.
func (r *projectRead) manifestOf(ctx context.Context, tool string) (plugin.Tool, bool, error) {
	if r.ask.Plugins.Root == "" {
		return plugin.Tool{}, false, nil
	}
	book, err := r.book()
	if err != nil {
		return plugin.Tool{}, false, err
	}
	p, found, err := pluginOf(ctx, r.ask.Plugins.Plugins, r.ask.Plugins.Root, tool, book.Identity.Tested)
	if err != nil || !found {
		return plugin.Tool{}, false, err
	}
	m := p.Manifest()
	if err := p.Close(); err != nil {
		return plugin.Tool{}, false, fmt.Errorf("close the plugin of %s: %w", tool, err)
	}
	return m, true, nil
}

// manifestConfig is the file a plugin's manifest has its tool read in the
// unit at dir. A file that is not there or cannot be told is an error,
// and so is a manifest that names none.
func manifestConfig(t toolReader, dir string) ([]project.ConfigFile, error) {
	file, missing, why, err := t.configFile(dir)
	switch {
	case err != nil:
		return nil, err
	case why != "" || missing != "":
		return nil, errors.New(why + missing)
	}
	return []project.ConfigFile{{Tool: t.manifest.Tool, Path: file}}, nil
}
