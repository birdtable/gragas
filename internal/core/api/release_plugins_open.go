package coreapi

// The plugins of one release, listed and opened as a project's own are.

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releasePlugins are the plugins of one release as a project's are: listed from
// the release and opened from its bundles as they were read, each held to its
// approval by the port that opens it. A harness's is none of a tool's, and is
// not listed.
type releasePlugins struct {
	port.Plugins
	shipped shippedBundles
}

// List is the tools' plugins the release ships, by name.
func (r releasePlugins) List(ctx context.Context, _ string) ([]model.PluginRef, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []model.PluginRef
	for _, p := range r.shipped {
		if !p.harness {
			out = append(out, p.ref())
		}
	}
	return out, nil
}

// Open is the plugin ref of the release, from the bundle that was read of it.
func (r releasePlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	return r.OpenFrom(ctx, r.shipped, root, ref)
}

// ref is the plugin's name and version.
func (p releasedPlugin) ref() model.PluginRef {
	return model.PluginRef{Name: p.row.Name, Version: p.row.Version}
}
