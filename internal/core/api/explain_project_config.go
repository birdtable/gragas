package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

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
	// a file the release places and the tool is run with is what check reads
	if m, found, err := r.manifestOf(ctx, tool); err != nil {
		return nil, err
	} else if found && (toolReader{manifest: m}).placedName() != "" {
		return r.pluginConfigOf(ctx, tool, dir)
	}
	for _, rd := range r.ask.Readers.Rows {
		none := rd.Kind == audit.KindNoConfig
		if rd.Tool == tool && (none || len(rd.Files) > 0 && rd.Kind != kindCountOnly) {
			if way, err := r.rowGivesWay(ctx, rd); err != nil {
				return nil, err
			} else if way {
				break
			}
			if none {
				return nil, nil // its plugin is asked with no file
			}
			files, err := project.ConfigSet(r.p.Tree, r.l, []project.ToolFiles{{Tool: tool, Files: rd.Files}}, dir)
			if err != nil {
				return nil, fmt.Errorf("find the config of %s: %w", tool, err)
			}
			return files, nil
		}
	}
	return r.pluginConfigOf(ctx, tool, dir)
}

// rowGivesWay is whether rd gives way to the installed plugin of its tool, by
// that plugin's manifest or as givesWay has it.
func (r *projectRead) rowGivesWay(ctx context.Context, rd Reader) (bool, error) {
	m, found, err := r.manifestOf(ctx, rd.Tool)
	if err != nil {
		return false, err
	}
	if found && slices.ContainsFunc(sourcesOf([]Reader{rd}), func(s audit.Source) bool { return givesWayTo(s, m) }) {
		return true, nil
	}
	return r.givesWay(ctx, rd)
}

// givesWay is whether rd gives way to the plugin of the release the lock holds,
// as check has it (givingWay).
func (r *projectRead) givesWay(ctx context.Context, rd Reader) (bool, error) {
	if !givesWayKind(rd.Kind) || r.l.Pin.Version == "" {
		return false, nil
	}
	got, err := heldAtLock(ctx, r.p, r.l, r.ask)
	if err != nil {
		return false, err
	}
	held, refused := releasedManifests(r.p.Tree, &got)
	return len(givingWay(sourcesOf([]Reader{rd}), held, refused)) == 0, nil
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
