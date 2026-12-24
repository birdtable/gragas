package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
)

// configOf is the config files of tool at the project's root: the nearest of
// the names its reader gives, none when the project has none. A tool with no
// such row is found by its plugin's manifest, as check finds it, and one that
// is not there or cannot be told is an error: it is never read as the tool's
// defaults.
func (r *projectRead) configOf(ctx context.Context, tool string) ([]project.ConfigFile, error) {
	for _, rd := range r.ask.Readers.Rows {
		// Its plugin is asked with no file.
		if rd.Tool == tool && rd.Kind == audit.KindNoConfig {
			return nil, nil
		}
		if rd.Tool == tool && len(rd.Files) > 0 && rd.Kind != kindCountOnly {
			files, err := project.ConfigSet(r.p.Tree, r.l, []project.ToolFiles{{Tool: tool, Files: rd.Files}}, "")
			if err != nil {
				return nil, fmt.Errorf("find the config of %s: %w", tool, err)
			}
			return files, nil
		}
	}
	return r.pluginConfigOf(ctx, tool)
}

// pluginConfigOf is configOf for a tool its plugin's manifest names the config
// of; none for a tool with no plugin, which reading its entries says.
func (r *projectRead) pluginConfigOf(ctx context.Context, tool string) ([]project.ConfigFile, error) {
	if r.ask.Plugins.Root == "" {
		return nil, nil
	}
	book, err := r.book()
	if err != nil {
		return nil, err
	}
	p, found, err := pluginOf(ctx, r.ask.Plugins.Plugins, r.ask.Plugins.Root, tool, book.Identity.Tested)
	if err != nil || !found {
		return nil, err
	}
	m := p.Manifest()
	if err := p.Close(); err != nil {
		return nil, fmt.Errorf("close the plugin of %s: %w", tool, err)
	}
	return manifestConfig(toolReader{tree: r.p.Tree, l: r.l, manifest: m})
}

// manifestConfig is the file a plugin's manifest has its tool read in the
// project's folder. A file that is not there or cannot be told is an error,
// and so is a manifest that names none.
func manifestConfig(t toolReader) ([]project.ConfigFile, error) {
	file, missing, why, err := t.configFile(t.l.Folder)
	switch {
	case err != nil:
		return nil, err
	case why != "" || missing != "":
		return nil, errors.New(why + missing)
	}
	return []project.ConfigFile{{Tool: t.manifest.Tool, Path: file}}, nil
}
